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
package middleware

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/waf"
	"github.com/gin-gonic/gin"
)

// wafRuntimeProvider 是测试替换点；生产环境始终返回按配置重建的运行时。
var wafRuntimeProvider = waf.Current

// WAF 是引擎级兜底中间件：它在路由注册前挂载，因此同时覆盖 /api 控制面、
// /v1 中继和前端页面。总开关关闭时只做一次原子读取便放行。
func WAF() gin.HandlerFunc {
	return func(c *gin.Context) {
		runtime := wafRuntimeProvider()
		if runtime == nil || !runtime.Enabled() {
			c.Next()
			return
		}
		// CORS 预检不检测，避免打断浏览器的正常跨域流程。
		if c.Request.Method == http.MethodOptions {
			c.Next()
			return
		}
		ip := waf.ResolveClientIP(c.Request.RemoteAddr, c.Request.Header.Get("X-Real-IP"), c.ClientIP())
		if runtime.IPWhitelisted(ip) {
			c.Next()
			return
		}
		if runtime.PathExcluded(c.Request.URL.Path) {
			c.Next()
			return
		}
		release, hit := runtime.Acquire(ip, time.Now())
		if hit != nil {
			handleWAFHit(c, hit, ip, nil)
			return
		}
		defer release()

		if hit := runtime.EvaluateMeta(c.Request, ip); hit != nil {
			handleWAFHit(c, hit, ip, nil)
			return
		}
		if runtime.ShouldInspectBody(c.Request) {
			if head, ok := readWAFBodyHead(c.Request, runtime.BodyLimit()); ok {
				if hit := runtime.EvaluateBody(c.Request, ip, head); hit != nil {
					// 只有正文检测这条路径才拿得到已读片段，随记录一起落库供事后核对。
					handleWAFHit(c, hit, ip, head)
					return
				}
			}
		}
		c.Next()
	}
}

// readWAFBodyHead 只读取正文头部用于检测，然后用 MultiReader 把已读部分
// 接回原正文，保证后续处理器拿到完整内容，也不整包缓冲大请求。
func readWAFBodyHead(req *http.Request, limit int) ([]byte, bool) {
	if limit <= 0 || req.Body == nil || req.Body == http.NoBody {
		return nil, false
	}
	original := req.Body
	head, err := io.ReadAll(io.LimitReader(original, int64(limit)))
	req.Body = wafBodyReader{Reader: io.MultiReader(bytes.NewReader(head), original), Closer: original}
	if err != nil || len(head) == 0 {
		return nil, false
	}
	return head, true
}

// wafBodyReader 把已读取的头部和剩余正文拼回去，并保留原始 Close 语义。
type wafBodyReader struct {
	io.Reader
	io.Closer
}

// handleWAFHit 记录命中并按处置动作决定拦截还是放行。
func handleWAFHit(c *gin.Context, hit *waf.Hit, ip string, bodyHead []byte) {
	recordWAFHit(c, hit, ip, bodyHead)
	if hit.Action == waf.ActionMonitor {
		c.Next()
		return
	}
	c.Header("X-WAF-Rule", hit.RuleID)
	if hit.RetryAfter > 0 {
		c.Header("Retry-After", strconv.Itoa(hit.RetryAfter))
	}
	if wantsWAFJSON(c.Request) {
		c.AbortWithStatusJSON(hit.Status, gin.H{
			"success": false,
			"message": "Request blocked by WAF",
			"error": gin.H{
				"message": "Request blocked by WAF",
				"type":    "waf_blocked",
				"code":    "waf_" + hit.RuleID,
			},
		})
		return
	}
	c.String(hit.Status, "Request blocked by WAF\n")
	c.Abort()
}

func recordWAFHit(c *gin.Context, hit *waf.Hit, ip string, bodyHead []byte) {
	request := c.Request
	model.EnqueueWAFHit(model.WAFHit{
		CreatedAt: time.Now().Unix(),
		Ip:        ip,
		Method:    request.Method,
		Path:      truncateWAFText(request.URL.Path, 512),
		Query:     sanitizeWAFQuery(request.URL.RawQuery),
		Body:      sanitizeWAFBody(bodyHead, request.Header.Get("Content-Type")),
		RuleId:    hit.RuleID,
		RuleName:  truncateWAFText(hit.RuleName, 128),
		Category:  hit.Category,
		Action:    hit.Action,
		Severity:  hit.Severity,
		Status:    hit.Status,
		UserAgent: truncateWAFText(request.UserAgent(), 512),
		RequestId: c.GetString(common.RequestIdKey),
		Matched:   truncateWAFText(hit.Matched, 255),
		Host:      truncateWAFText(request.Host, 255),
	})
}

// 命中记录里出现的敏感查询参数一律打码，绝不落明文凭据。
var wafSensitiveQueryKeys = map[string]bool{
	"key": true, "api_key": true, "apikey": true, "token": true,
	"access_token": true, "refresh_token": true, "password": true, "passwd": true,
	"secret": true, "client_secret": true, "signature": true, "sig": true, "auth": true,
}

func sanitizeWAFQuery(raw string) string {
	if raw == "" {
		return ""
	}
	values, err := url.ParseQuery(raw)
	if err != nil {
		return truncateWAFText(raw, 1024)
	}
	for key := range values {
		if wafSensitiveQueryKeys[strings.ToLower(key)] {
			values[key] = []string{"***"}
		}
	}
	return truncateWAFText(values.Encode(), 1024)
}

func truncateWAFText(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}

// wantsWAFJSON 决定拦截响应用 JSON 还是纯文本：API/中继给 JSON，浏览器页面
// 给一段可读文本。
func wantsWAFJSON(request *http.Request) bool {
	path := request.URL.Path
	for _, prefix := range []string{"/api/", "/v1", "/mj/", "/pg/", "/v1beta/"} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return strings.Contains(request.Header.Get("Accept"), "application/json")
}

// wafBodyRecordLimit 是请求体入库上限。请求体只用于事后核对命中原因、不做回放，
// 保留头部即可，避免攻击流量把记录表写大。
const wafBodyRecordLimit = 2048

// wafSensitiveBodyPattern 匹配 JSON 正文里的敏感字段值，入库前统一打码。
var wafSensitiveBodyPattern = regexp.MustCompile(`(?i)"(key|api_key|apikey|token|access_token|refresh_token|password|passwd|secret|client_secret|signature|sig|auth|authorization)"\s*:\s*"(?:[^"\\]|\\.)*"`)

// sanitizeWAFBody 把已读的正文头部转成可入库片段：先打码、再截断，并保证结果
// 是合法 UTF-8——二进制正文或半截多字节字符会让 MySQL 的 utf8mb4 写入失败，
// 进而连带丢掉整批命中记录。
func sanitizeWAFBody(head []byte, contentType string) string {
	if len(head) == 0 {
		return ""
	}
	text := strings.ToValidUTF8(string(head), "")
	lowerType := strings.ToLower(contentType)
	if strings.Contains(lowerType, "application/x-www-form-urlencoded") {
		// 表单正文与查询串同构，复用同一套打码规则。
		text = sanitizeWAFQuery(text)
	} else if strings.Contains(lowerType, "json") {
		text = wafSensitiveBodyPattern.ReplaceAllString(text, `"${1}":"***"`)
	}
	if len(text) <= wafBodyRecordLimit {
		return text
	}
	cut := wafBodyRecordLimit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}
