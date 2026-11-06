package channel

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	mathrand "math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewTaskAPIRequestInheritsClientCancellation(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	requestContext, cancel := context.WithCancel(context.Background())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(requestContext)

	upstream, err := newTaskAPIRequest(c, "https://provider.example/tasks", nil)
	require.NoError(t, err)
	cancel()

	require.ErrorIs(t, upstream.Context().Err(), context.Canceled)
}

func TestProcessHeaderOverride_ChannelTestSkipsPassthroughRules(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Request.Header.Set("X-Trace-Id", "trace-123")

	info := &relaycommon.RelayInfo{
		IsChannelTest: true,
		ChannelMeta: &relaycommon.ChannelMeta{
			HeadersOverride: map[string]any{
				"*": "",
			},
		},
	}

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	require.Empty(t, headers)
}

func TestProcessHeaderOverride_ChannelTestSkipsClientHeaderPlaceholder(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Request.Header.Set("X-Trace-Id", "trace-123")

	info := &relaycommon.RelayInfo{
		IsChannelTest: true,
		ChannelMeta: &relaycommon.ChannelMeta{
			HeadersOverride: map[string]any{
				"X-Upstream-Trace": "{client_header:X-Trace-Id}",
			},
		},
	}

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	_, ok := headers["x-upstream-trace"]
	require.False(t, ok)
}

func TestProcessHeaderOverride_NonTestKeepsClientHeaderPlaceholder(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Request.Header.Set("X-Trace-Id", "trace-123")

	info := &relaycommon.RelayInfo{
		IsChannelTest: false,
		ChannelMeta: &relaycommon.ChannelMeta{
			HeadersOverride: map[string]any{
				"X-Upstream-Trace": "{client_header:X-Trace-Id}",
			},
		},
	}

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	require.Equal(t, "trace-123", headers["x-upstream-trace"])
}

func TestProcessHeaderOverride_RuntimeOverrideIsFinalHeaderMap(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

	info := &relaycommon.RelayInfo{
		IsChannelTest:             false,
		UseRuntimeHeadersOverride: true,
		RuntimeHeadersOverride: map[string]any{
			"x-static":  "runtime-value",
			"x-runtime": "runtime-only",
		},
		ChannelMeta: &relaycommon.ChannelMeta{
			HeadersOverride: map[string]any{
				"X-Static": "legacy-value",
				"X-Legacy": "legacy-only",
			},
		},
	}

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	require.Equal(t, "runtime-value", headers["x-static"])
	require.Equal(t, "runtime-only", headers["x-runtime"])
	_, exists := headers["x-legacy"]
	require.False(t, exists)
}

func TestProcessHeaderOverride_PassthroughSkipsAcceptEncoding(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Request.Header.Set("X-Trace-Id", "trace-123")
	ctx.Request.Header.Set("Accept-Encoding", "gzip")

	info := &relaycommon.RelayInfo{
		IsChannelTest: false,
		ChannelMeta: &relaycommon.ChannelMeta{
			HeadersOverride: map[string]any{
				"*": "",
			},
		},
	}

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	require.Equal(t, "trace-123", headers["x-trace-id"])

	_, hasAcceptEncoding := headers["accept-encoding"]
	require.False(t, hasAcceptEncoding)
}

func TestProcessHeaderOverride_PassHeadersTemplateSetsRuntimeHeaders(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	ctx.Request.Header.Set("Originator", "Codex CLI")
	ctx.Request.Header.Set("Session_id", "sess-123")

	info := &relaycommon.RelayInfo{
		IsChannelTest: false,
		RequestHeaders: map[string]string{
			"Originator": "Codex CLI",
			"Session_id": "sess-123",
		},
		ChannelMeta: &relaycommon.ChannelMeta{
			ParamOverride: map[string]any{
				"operations": []any{
					map[string]any{
						"mode":  "pass_headers",
						"value": []any{"Originator", "Session_id", "X-Codex-Beta-Features"},
					},
				},
			},
			HeadersOverride: map[string]any{
				"X-Static": "legacy-value",
			},
		},
	}

	_, err := relaycommon.ApplyParamOverrideWithRelayInfo([]byte(`{"model":"gpt-4.1"}`), info)
	require.NoError(t, err)
	require.True(t, info.UseRuntimeHeadersOverride)
	require.Equal(t, "Codex CLI", info.RuntimeHeadersOverride["originator"])
	require.Equal(t, "sess-123", info.RuntimeHeadersOverride["session_id"])
	_, exists := info.RuntimeHeadersOverride["x-codex-beta-features"]
	require.False(t, exists)
	require.Equal(t, "legacy-value", info.RuntimeHeadersOverride["x-static"])

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	require.Equal(t, "Codex CLI", headers["originator"])
	require.Equal(t, "sess-123", headers["session_id"])
	_, exists = headers["x-codex-beta-features"]
	require.False(t, exists)

	upstreamReq := httptest.NewRequest(http.MethodPost, "https://example.com/v1/responses", nil)
	applyHeaderOverrideToRequest(upstreamReq, headers)
	require.Equal(t, "Codex CLI", upstreamReq.Header.Get("Originator"))
	require.Equal(t, "sess-123", upstreamReq.Header.Get("Session_id"))
	require.Empty(t, upstreamReq.Header.Get("X-Codex-Beta-Features"))
}

func TestToWebSocketURL(t *testing.T) {
	for input, want := range map[string]string{
		"https://api.openai.com/v1/responses":             "wss://api.openai.com/v1/responses",
		"http://127.0.0.1:3000/v1/responses":              "ws://127.0.0.1:3000/v1/responses",
		"wss://chatgpt.com/backend-api/codex/responses":   "wss://chatgpt.com/backend-api/codex/responses",
		"ws://127.0.0.1:3000/backend-api/codex/responses": "ws://127.0.0.1:3000/backend-api/codex/responses",
	} {
		assert.Equal(t, want, toWebSocketURL(input), input)
	}
}

func gzipTestInfo() *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelId:      28,
			ChannelSetting: dto.ChannelSettings{RequestGzip: true},
		},
	}
}

func TestCompressRequestBodyGzipsJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

	// 真实上下文里的 JSON 有大量重复键与中文，压缩比很稳定。
	plain := bytes.Repeat([]byte(`{"role":"user","content":"请解释一下这个函数的作用，并给出调用示例。"},`), 200)
	body, plainBytes, gzipped, err := compressRequestBody(ctx, gzipTestInfo(), bytes.NewReader(plain))
	require.NoError(t, err)
	require.True(t, gzipped)
	require.Equal(t, plain, plainBytes, "明文要留一份给失败回退")

	// 交给 http.NewRequest 后，ContentLength 与 GetBody 都要能被推出：自动
	// 重试靠 GetBody 重发同一份压缩字节，缺了就会发空体。
	req, err := http.NewRequest(http.MethodPost, "http://upstream.example/v1/chat/completions", body)
	require.NoError(t, err)
	require.NotNil(t, req.GetBody)
	require.Greater(t, req.ContentLength, int64(0))
	require.Less(t, req.ContentLength, int64(len(plain)))

	replayed, err := req.GetBody()
	require.NoError(t, err)
	raw, err := io.ReadAll(replayed)
	require.NoError(t, err)
	reader, err := gzip.NewReader(bytes.NewReader(raw))
	require.NoError(t, err)
	decoded, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Equal(t, plain, decoded)
}

func TestCompressRequestBodySkipsWhenDisabledOrSmallOrIncompressible(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

	info := gzipTestInfo()
	info.ChannelSetting.RequestGzip = false
	body := bytes.Repeat([]byte(`{"messages":[]}`), 500)
	_, _, gzipped, err := compressRequestBody(ctx, info, bytes.NewReader(body))
	require.NoError(t, err)
	require.False(t, gzipped, "关掉开关就按原样发送")

	small := []byte(`{"model":"gpt"}`)
	_, _, gzipped, err = compressRequestBody(ctx, gzipTestInfo(), bytes.NewReader(small))
	require.NoError(t, err)
	require.False(t, gzipped)

	// 不可压缩内容：压完更大就退回原文，避免只换来一次上游解压。
	incompressible := make([]byte, 4096)
	mathrand.New(mathrand.NewSource(1)).Read(incompressible)
	_, _, gzipped, err = compressRequestBody(ctx, gzipTestInfo(), bytes.NewReader(incompressible))
	require.NoError(t, err)
	require.False(t, gzipped)
}

func TestCompressRequestBodyLeavesAlreadyEncodedBodyAlone(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Request.Header.Set("Content-Encoding", "gzip")

	plain := bytes.Repeat([]byte(`{"messages":[]}`), 500)
	body, _, gzipped, err := compressRequestBody(ctx, gzipTestInfo(), bytes.NewReader(plain))
	require.NoError(t, err)
	require.False(t, gzipped)
	raw, err := io.ReadAll(body)
	require.NoError(t, err)
	require.Equal(t, plain, raw)
}

func TestGzipRejectionDetection(t *testing.T) {
	newResponse := func(status int, payload string) *http.Response {
		return &http.Response{
			StatusCode: status,
			Body:       io.NopCloser(strings.NewReader(payload)),
			Header:     make(http.Header),
		}
	}

	// 上游把 gzip 字节当 JSON 解析时的典型报错。
	require.True(t, looksLikeEncodingRejection(newResponse(http.StatusBadRequest,
		`{"error":{"message":"invalid character '' looking for beginning of value"}}`)))
	require.True(t, looksLikeEncodingRejection(newResponse(http.StatusUnsupportedMediaType, ``)))
	// 普通业务错误不触发回退：否则每次 400 都要多打一次上游。
	require.False(t, looksLikeEncodingRejection(newResponse(http.StatusBadRequest,
		`{"error":{"message":"upstream account quota exhausted"}}`)))
	require.False(t, looksLikeEncodingRejection(newResponse(http.StatusUnauthorized, ``)))

	// 判定不能吃掉响应体：调用方之后还要读它。
	resp := newResponse(http.StatusBadRequest, `{"error":{"message":"invalid character"}}`)
	require.True(t, looksLikeEncodingRejection(resp))
	rest, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Contains(t, string(rest), "invalid character")
}

func TestChannelGzipTemporarilyOffExpires(t *testing.T) {
	gzipUnsupportedChannels.Delete(4242)
	require.False(t, channelGzipTemporarilyOff(4242))
	markChannelGzipUnsupported(4242)
	require.True(t, channelGzipTemporarilyOff(4242))
	gzipUnsupportedChannels.Store(4242, time.Now().Add(-time.Second))
	require.False(t, channelGzipTemporarilyOff(4242))
	gzipUnsupportedChannels.Delete(4242)
}
