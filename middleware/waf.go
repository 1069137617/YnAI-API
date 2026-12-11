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

// wafHitEnqueue 是测试替换点；生产环境直接把命中记录投进异步批量写库队列。
var wafHitEnqueue = model.EnqueueWAFHit

// wafBodyCapture 是测试替换点；生产环境把被拦截的控制面正文完整落盘。
var wafBodyCapture = waf.CaptureBody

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
		// 被排除的路径（含 /api/waf 自身）不参与任何判定，被封的运营也能随时进页面解封。
		if runtime.PathExcluded(c.Request.URL.Path) {
			c.Next()
			return
		}
		// 自动封禁优先于所有规则：封禁期内直接 403，并且不写拦截记录——被封 IP 的
		// 持续流量会把记录表写满，封禁效果由封禁列表里的拦截计数体现。
		if hit := runtime.CheckBan(ip, c.Request.URL.Path, time.Now()); hit != nil {
			abortWAFRequest(c, hit)
			return
		}
		release, hit := runtime.Acquire(ip, c.Request.URL.Path, time.Now())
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

// handleWAFHit 记录命中并按处置动作决定拦截还是放行。仅记录模式下请求照常执行，
// 真实响应码要等业务处理完才拿得到，所以这类记录放到 c.Next() 之后落库。
func handleWAFHit(c *gin.Context, hit *waf.Hit, ip string, bodyHead []byte) {
	if hit.Action == waf.ActionMonitor {
		status := 0
		defer func() {
			if status == 0 {
				// 下游 panic 时由 gin 的 Recovery 统一回 500，这里按 500 记账。
				status = http.StatusInternalServerError
			}
			recordWAFHit(c, hit, ip, bodyHead, status, nil)
			noteWAFAttack(hit, ip, c.Request.URL.Path)
		}()
		c.Next()
		status = c.Writer.Status()
		return
	}
	// 拦截前先把正文读出来落盘：此刻客户端还没收到 403，正文仍在连接里，
	// 采到的才是完整内容。采集是尽力而为——它出任何异常都只丢正文文件，
	// 绝不能让这条拦截记录跟着消失。
	var captured *waf.CapturedBody
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				common.SysError(common.LogText("WAF body capture failed: %v", recovered))
			}
		}()
		captured = wafBodyCapture(c.Writer, c.Request)
	}()
	recordWAFHit(c, hit, ip, bodyHead, hit.Status, captured)
	noteWAFAttack(hit, ip, c.Request.URL.Path)
	abortWAFRequest(c, hit)
}

// noteWAFAttack 把这次命中计入攻击次数，达到阈值即封禁该 IP 并打一行系统日志。
// CC 限流不计入（由 waf.RecordAttack 内部排除）。
func noteWAFAttack(hit *waf.Hit, ip, path string) {
	runtime := wafRuntimeProvider()
	if runtime == nil {
		return
	}
	until, banned := runtime.RecordAttack(ip, hit.RuleID, path, time.Now())
	if banned {
		common.SysLog(common.LogText("WAF auto ban: %s blocked until %s (rule %s)", ip, until.Format(time.RFC3339), hit.RuleID))
	}
}

// abortWAFRequest 用命中给出的状态码中断请求并返回统一报文。对外只回一个请求 ID，
// 不带拦截类型、规则名、规则 ID 或错误码：这些细节留在服务端命中记录里，避免把
// 规则反馈送给攻击者用于探测和绕过。
func abortWAFRequest(c *gin.Context, hit *waf.Hit) {
	// Retry-After 是 429 退避的标准语义，只表达「多久之后可以再试」，
	// 不涉及拦截类型，因此保留。
	if hit.RetryAfter > 0 {
		c.Header("Retry-After", strconv.Itoa(hit.RetryAfter))
	}
	// 请求 ID 由 RequestId 中间件提前写入上下文；取不到时保持空字符串，
	// 不在这里临时生成，以免与访问日志里的 ID 对不上。
	requestID := c.GetString(common.RequestIdKey)
	if wantsWAFJSON(c.Request) {
		c.AbortWithStatusJSON(hit.Status, gin.H{
			"success":    false,
			"message":    "Request blocked",
			"request_id": requestID,
		})
		return
	}
	if requestID == "" {
		c.String(hit.Status, "Request blocked.\n")
		c.Abort()
		return
	}
	c.String(hit.Status, "Request blocked. Request id: "+requestID+"\n")
	c.Abort()
}

// recordWAFHit 落一条命中记录。status 是这次请求真实返回给客户端的状态码，
// hit.Status 另存为 WafStatus，用来区分「规则判决」与「实际结果」。captured
// 为 nil 表示这次没有采集正文文件。
func recordWAFHit(c *gin.Context, hit *waf.Hit, ip string, bodyHead []byte, status int, captured *waf.CapturedBody) {
	request := c.Request
	record := model.WAFHit{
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
		Status:    status,
		WafStatus: hit.Status,
		UserAgent: truncateWAFText(request.UserAgent(), 512),
		RequestId: c.GetString(common.RequestIdKey),
		Matched:   truncateWAFText(hit.Matched, 255),
		Host:      truncateWAFText(request.Host, 255),
	}
	if captured != nil {
		record.BodyFile = captured.File
		record.BodyBytes = captured.Bytes
		record.BodyTruncated = captured.Truncated
	}
	wafHitEnqueue(record)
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
