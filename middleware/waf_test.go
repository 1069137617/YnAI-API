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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/waf"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// wafTestRuntime 编译一个用于中间件测试的运行时，并把命中记录截获到返回值里。
func wafTestRuntime(t *testing.T, cfg waf.Config) (*waf.Runtime, *[]model.WAFHit) {
	t.Helper()
	runtime := waf.Build(cfg)
	recorded := &[]model.WAFHit{}
	previousRuntime, previousEnqueue := wafRuntimeProvider, wafHitEnqueue
	wafRuntimeProvider = func() *waf.Runtime { return runtime }
	wafHitEnqueue = func(hit model.WAFHit) { *recorded = append(*recorded, hit) }
	t.Cleanup(func() {
		wafRuntimeProvider, wafHitEnqueue = previousRuntime, previousEnqueue
	})
	return runtime, recorded
}

// serveWAFRequest 用真实 gin 引擎跑一次请求，返回响应记录器。
func serveWAFRequest(t *testing.T, method, target, remoteAddr, userAgent string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(WAF())
	engine.Handle(method, target, func(c *gin.Context) {
		// 201 用来区分「业务真实响应」与 WAF 判决码 403，避免两者撞车。
		c.String(http.StatusCreated, "ok")
	})
	request := httptest.NewRequest(method, target, nil)
	request.RemoteAddr = remoteAddr
	request.Header.Set("User-Agent", userAgent)
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	return recorder
}

// serveWAFBodyRequest 用真实 gin 引擎跑一次带正文的请求，返回响应记录器。
func serveWAFBodyRequest(t *testing.T, method, target, body, remoteAddr, userAgent string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(WAF())
	engine.Handle(method, target, func(c *gin.Context) {
		c.String(http.StatusCreated, "ok")
	})
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.RemoteAddr = remoteAddr
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	return recorder
}

// 拦截模式下的控制面 POST 要采集正文并写进记录；仅记录模式不采集。
func TestWAFBlockCapturesControlPlaneBody(t *testing.T) {
	previousCapture := wafBodyCapture
	captured := &waf.CapturedBody{File: "1764000000000000000-0001.body", Bytes: 12, Truncated: false}
	var calls int
	wafBodyCapture = func(_ http.ResponseWriter, _ *http.Request) *waf.CapturedBody {
		calls++
		return captured
	}
	t.Cleanup(func() { wafBodyCapture = previousCapture })

	_, recorded := wafTestRuntime(t, waf.Config{
		Enabled: true,
		Mode:    waf.ModeBlock,
	})

	recorder := serveWAFBodyRequest(t, http.MethodPost, "/api/user/manage", `{"name":"x"}`, "203.0.113.44:5555", "sqlmap/1.7")

	require.Equal(t, http.StatusForbidden, recorder.Code)
	assert.Equal(t, 1, calls, "拦截时采集一次")
	require.Len(t, *recorded, 1)
	record := (*recorded)[0]
	assert.Equal(t, captured.File, record.BodyFile)
	assert.Equal(t, captured.Bytes, record.BodyBytes)
	assert.False(t, record.BodyTruncated)

	wafBodyCapture = func(_ http.ResponseWriter, _ *http.Request) *waf.CapturedBody {
		calls++
		return captured
	}
	_, recorded = wafTestRuntime(t, waf.Config{
		Enabled: true,
		Mode:    waf.ModeMonitor,
	})
	recorder = serveWAFBodyRequest(t, http.MethodPost, "/api/user/manage", `{"name":"x"}`, "203.0.113.45:5555", "sqlmap/1.7")

	require.Equal(t, http.StatusCreated, recorder.Code)
	assert.Equal(t, 1, calls, "仅记录模式不采集")
	require.Len(t, *recorded, 1)
	assert.Empty(t, (*recorded)[0].BodyFile)
}

// 仅记录模式下请求照常放行，落库的必须是真实响应码，规则判决码另存 waf_status。
func TestWAFMonitorRecordsActualStatus(t *testing.T) {
	_, recorded := wafTestRuntime(t, waf.Config{
		Enabled: true,
		Mode:    waf.ModeMonitor,
	})

	recorder := serveWAFRequest(t, http.MethodGet, "/api/status", "203.0.113.41:5555", "sqlmap/1.7")

	require.Equal(t, http.StatusCreated, recorder.Code)
	require.Len(t, *recorded, 1)
	record := (*recorded)[0]
	assert.Equal(t, waf.RuleScannerUserAgent, record.RuleId)
	assert.Equal(t, waf.ActionMonitor, record.Action)
	assert.Equal(t, http.StatusCreated, record.Status, "仅记录模式下 status 必须是真实响应码")
	assert.Equal(t, waf.StatusBlocked, record.WafStatus, "waf_status 保留规则判决码")
}

// 拦截模式下请求被中断，真实响应码就是 WAF 判决码。
func TestWAFBlockRecordsBlockedStatus(t *testing.T) {
	_, recorded := wafTestRuntime(t, waf.Config{
		Enabled: true,
		Mode:    waf.ModeBlock,
	})

	recorder := serveWAFRequest(t, http.MethodGet, "/api/status", "203.0.113.42:5555", "sqlmap/1.7")

	require.Equal(t, http.StatusForbidden, recorder.Code)
	require.Len(t, *recorded, 1)
	assert.Equal(t, http.StatusForbidden, (*recorded)[0].Status)
	assert.Equal(t, http.StatusForbidden, (*recorded)[0].WafStatus)
}

// 攻击次数达到阈值后，封禁期内所有请求一律 403，且不再写拦截记录。
func TestWAFAutoBanBlocksFollowingRequests(t *testing.T) {
	const ip = "203.0.113.43"
	runtime, recorded := wafTestRuntime(t, waf.Config{
		Enabled:      true,
		Mode:         waf.ModeMonitor,
		BanEnabled:   true,
		BanThreshold: 2,
		BanWindow:    time.Minute,
		BanDuration:  time.Hour,
	})
	defer runtime.Unban(ip)

	for range 2 {
		recorder := serveWAFRequest(t, http.MethodGet, "/api/status", ip+":5555", "sqlmap/1.7")
		require.Equal(t, http.StatusCreated, recorder.Code)
	}
	require.Len(t, *recorded, 2, "封禁前两次命中都要落库")

	blocked := serveWAFRequest(t, http.MethodGet, "/api/status", ip+":5555", "sqlmap/1.7")
	assert.Equal(t, http.StatusForbidden, blocked.Code)
	assert.Equal(t, waf.RuleAutoBan, blocked.Header().Get("X-WAF-Rule"))
	assert.Positive(t, blocked.Header().Get("Retry-After"))
	assert.Len(t, *recorded, 2, "封禁期内的请求不写拦截记录")

	bans := runtime.Bans(time.Now())
	require.Len(t, bans, 1)
	assert.Equal(t, ip, bans[0].Ip)
	assert.Equal(t, 2, bans[0].Hits)
	assert.EqualValues(t, 1, bans[0].Blocked)
}

// 页面类路径走纯文本拦截报文，记录必须照写：响应分支不能成为丢记录的出口。
func TestWAFPageBlockStillRecords(t *testing.T) {
	previousCapture := wafBodyCapture
	wafBodyCapture = func(_ http.ResponseWriter, _ *http.Request) *waf.CapturedBody { return nil }
	t.Cleanup(func() { wafBodyCapture = previousCapture })

	_, recorded := wafTestRuntime(t, waf.Config{
		Enabled: true,
		Mode:    waf.ModeBlock,
	})

	recorder := serveWAFRequest(t, http.MethodGet, "/.env", "203.0.113.46:5555", "Mozilla/5.0")

	require.Equal(t, http.StatusForbidden, recorder.Code)
	assert.Equal(t, "Request blocked by WAF\n", recorder.Body.String(), "页面路径给纯文本报文")
	require.Len(t, *recorded, 1)
	assert.Equal(t, waf.RuleProbePath, (*recorded)[0].RuleId)
	assert.Equal(t, http.StatusForbidden, (*recorded)[0].Status)
}
