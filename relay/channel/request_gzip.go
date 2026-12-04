/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
package channel

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/relay/common"

	"github.com/gin-gonic/gin"
)

// 上游请求体自动 gzip（渠道级开关 request_gzip）。
//
// 语义：开了就「先压后发」，上游不认压缩体时自动回退一次明文，并把该渠道
// 记成「暂不支持 gzip」一段时间，期间直接发明文——一次探测换整段时间的干净
// 链路。关掉则完全按原样发送。
//
// 大上下文请求（几十万 token）压完通常只剩 1/3，走 EasyTier 这类虚拟组网时
// 省的是隧道上行，也压掉首字前排队的时间。公开 API 大多不支持压缩请求体，
// 所以必须带回退，不能一刀切开在所有渠道上。
const (
	// 小请求压了也省不下几个字节，gzip 头 + CPU 换不回来。
	gzipRequestBodyMinBytes = 1024
	// 压缩只服务 JSON 中继（multipart/实时各有入口）；超过这个体积就不为
	// 压缩再翻一倍内存，直接按原样发。
	gzipRequestBodyMaxBytes = 64 << 20
	// 判定「上游不接受压缩体」时最多看多少响应体。
	gzipFallbackPeekBytes = 64 << 10
	// 探测失败后多久再试一次 gzip。太长则上游升级后一直压不上，太短则反复
	// 白跑一次请求。
	gzipUnsupportedTTL = time.Hour
)

// gzipUnsupportedChannels 记录暂时不要压的渠道：channelID -> 到期时间。
// 只存在进程内，重启即清空，所以只是「探测缓存」而不是配置。
var gzipUnsupportedChannels sync.Map

// compressRequestBody 把请求体整体读出后按 gzip 发送。
// 返回的 reader 是 *bytes.Reader：http.NewRequest 会据此推出 ContentLength 与
// GetBody，传输层重试才能重发同一份压缩字节；plain 留给失败回退。
func compressRequestBody(c *gin.Context, info *common.RelayInfo, body io.Reader) (io.Reader, []byte, bool, error) {
	if body == nil || info == nil || !info.ChannelSetting.RequestGzip {
		return body, nil, false, nil
	}
	// 客户端已经压过一层（入口中间件没解）就别再套一层。
	if c != nil && c.Request != nil && c.GetHeader("Content-Encoding") != "" {
		return body, nil, false, nil
	}
	if channelGzipTemporarilyOff(info.ChannelId) {
		return body, nil, false, nil
	}
	// 已知体积的超大体（例如落盘的 BodyStorage）不为此再读进内存。
	if sized, ok := body.(interface{ Size() int64 }); ok && sized.Size() > gzipRequestBodyMaxBytes {
		return body, nil, false, nil
	}
	data, err := io.ReadAll(body)
	if err != nil {
		return nil, nil, false, fmt.Errorf("read request body failed: %w", err)
	}
	if len(data) < gzipRequestBodyMinBytes || len(data) > gzipRequestBodyMaxBytes {
		return bytes.NewReader(data), data, false, nil
	}
	var buf bytes.Buffer
	buf.Grow(len(data) / 3)
	zw := gzip.NewWriter(&buf)
	if _, err = zw.Write(data); err == nil {
		err = zw.Close()
	} else {
		_ = zw.Close()
	}
	if err != nil {
		return nil, nil, false, fmt.Errorf("gzip request body failed: %w", err)
	}
	// 压不动的体（随机串、已压缩内容）直接发原文，别让上游多花一次解压。
	if buf.Len() >= len(data) {
		return bytes.NewReader(data), data, false, nil
	}
	return bytes.NewReader(buf.Bytes()), data, true, nil
}

// retryWithoutGzip 在「上游看起来是拒绝了压缩编码」时用明文重放一次请求。
// 只有重放成功才把渠道记成暂不支持，避免把上游自己的 400 误判成编码问题。
func retryWithoutGzip(c *gin.Context, req *http.Request, resp *http.Response, info *common.RelayInfo, plain []byte) (*http.Response, error) {
	if resp == nil || plain == nil || !looksLikeEncodingRejection(resp) {
		return resp, nil
	}
	retry := req.Clone(req.Context())
	retry.Body = io.NopCloser(bytes.NewReader(plain))
	retry.ContentLength = int64(len(plain))
	retry.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(plain)), nil
	}
	retry.Header.Del("Content-Encoding")
	retry.Header.Del("Content-Length")

	retried, err := doRequest(c, retry, info)
	if err != nil {
		// 重放连传输层都没走通：保留原始响应，让调用方按压缩失败上报。
		logger.LogWarn(c, fmt.Sprintf("gzip fallback request failed: %s", err.Error()))
		return resp, nil
	}
	_ = resp.Body.Close()
	markChannelGzipUnsupported(info.ChannelId)
	logger.LogInfo(c, fmt.Sprintf("channel %d rejected gzip request body (status %d), resending identity and skipping gzip for %s",
		info.ChannelId, resp.StatusCode, gzipUnsupportedTTL))
	return retried, nil
}

// looksLikeEncodingRejection 判断这次失败是否大概率由压缩请求体引起。
// 415 直接命中；400/422 看响应体的关键字——上游把 gzip 字节当 JSON 解析时，
// 报错里会带 invalid character / unexpected token 这类字样。
func looksLikeEncodingRejection(resp *http.Response) bool {
	switch resp.StatusCode {
	case http.StatusUnsupportedMediaType:
		return true
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
	default:
		return false
	}
	body, err := peekResponseBody(resp, gzipFallbackPeekBytes)
	if err != nil {
		return false
	}
	text := strings.ToLower(string(body))
	for _, hint := range []string{
		"content-encoding",
		"content encoding",
		"unsupported media",
		"gzip",
		"decompress",
		"invalid character",
		"unexpected token",
		"could not parse the json",
		"could not parse json",
		"invalid json",
	} {
		if strings.Contains(text, hint) {
			return true
		}
	}
	return false
}

// peekResponseBody 读走一小段响应体再拼回 resp.Body，判定逻辑不能吃掉原始内容。
func peekResponseBody(resp *http.Response, limit int64) ([]byte, error) {
	if resp.Body == nil {
		return nil, nil
	}
	head, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	rest := resp.Body
	resp.Body = &peekedBody{Reader: io.MultiReader(bytes.NewReader(head), rest), closer: rest}
	return head, err
}

type peekedBody struct {
	io.Reader
	closer io.Closer
}

func (p *peekedBody) Close() error { return p.closer.Close() }

func channelGzipTemporarilyOff(channelID int) bool {
	if channelID <= 0 {
		return false
	}
	value, ok := gzipUnsupportedChannels.Load(channelID)
	if !ok {
		return false
	}
	if expiry, ok := value.(time.Time); ok && time.Now().After(expiry) {
		gzipUnsupportedChannels.Delete(channelID)
		return false
	}
	return true
}

func markChannelGzipUnsupported(channelID int) {
	if channelID <= 0 {
		return
	}
	gzipUnsupportedChannels.Store(channelID, time.Now().Add(gzipUnsupportedTTL))
}
