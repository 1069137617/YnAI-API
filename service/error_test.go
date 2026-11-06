package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestResetStatusCode(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name             string
		statusCode       int
		statusCodeConfig string
		expectedCode     int
	}{
		{
			name:             "map string value",
			statusCode:       429,
			statusCodeConfig: `{"429":"503"}`,
			expectedCode:     503,
		},
		{
			name:             "map int value",
			statusCode:       429,
			statusCodeConfig: `{"429":503}`,
			expectedCode:     503,
		},
		{
			name:             "skip invalid string value",
			statusCode:       429,
			statusCodeConfig: `{"429":"bad-code"}`,
			expectedCode:     429,
		},
		{
			name:             "skip status code 200",
			statusCode:       200,
			statusCodeConfig: `{"200":503}`,
			expectedCode:     200,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			newAPIError := &types.NewAPIError{
				StatusCode: tc.statusCode,
			}
			ResetStatusCode(newAPIError, tc.statusCodeConfig)
			require.Equal(t, tc.expectedCode, newAPIError.StatusCode)
		})
	}
}

func TestRelayErrorHandlerTruncatesInvalidJSONBodyInLog(t *testing.T) {
	withDebugEnabled(t, false)

	body := strings.Repeat("b", common.LocalLogContentLimit+256)
	var logBuffer bytes.Buffer

	common.LogWriterMu.Lock()
	oldWriter := gin.DefaultErrorWriter
	gin.DefaultErrorWriter = &logBuffer
	common.LogWriterMu.Unlock()
	t.Cleanup(func() {
		common.LogWriterMu.Lock()
		gin.DefaultErrorWriter = oldWriter
		common.LogWriterMu.Unlock()
	})

	resp := &http.Response{
		StatusCode: http.StatusInternalServerError,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	newAPIError := RelayErrorHandler(context.Background(), resp, false)

	require.NotNil(t, newAPIError)
	require.Equal(t, "bad response status code 500", newAPIError.Error())
	require.Contains(t, logBuffer.String(), "[truncated")
	require.Contains(t, logBuffer.String(), fmt.Sprintf("original_length=%d", len(body)))
	require.NotContains(t, logBuffer.String(), strings.Repeat("b", common.LocalLogContentLimit+1))
}

func TestRelayErrorHandlerKeepsStructuredErrorMessage(t *testing.T) {
	message := strings.Repeat("c", common.LocalLogContentLimit+256)
	body := `{"message":"` + message + `"}`
	resp := &http.Response{
		StatusCode: http.StatusInternalServerError,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	newAPIError := RelayErrorHandler(context.Background(), resp, false)

	require.NotNil(t, newAPIError)
	require.Equal(t, message, newAPIError.Error())
}

func TestRelayErrorHandlerKeepsOpenAIErrorMessage(t *testing.T) {
	message := strings.Repeat("d", common.LocalLogContentLimit+256)
	body := `{"error":{"message":"` + message + `","type":"server_error","code":"server_error"}}`
	resp := &http.Response{
		StatusCode: http.StatusInternalServerError,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	newAPIError := RelayErrorHandler(context.Background(), resp, false)

	require.NotNil(t, newAPIError)
	require.Equal(t, message, newAPIError.Error())
}

func TestRelayErrorHandlerKeepsInvalidJSONBodyInDebugLog(t *testing.T) {
	withDebugEnabled(t, true)

	body := strings.Repeat("e", common.LocalLogContentLimit+256)
	var logBuffer bytes.Buffer

	common.LogWriterMu.Lock()
	oldWriter := gin.DefaultErrorWriter
	gin.DefaultErrorWriter = &logBuffer
	common.LogWriterMu.Unlock()
	t.Cleanup(func() {
		common.LogWriterMu.Lock()
		gin.DefaultErrorWriter = oldWriter
		common.LogWriterMu.Unlock()
	})

	resp := &http.Response{
		StatusCode: http.StatusInternalServerError,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	newAPIError := RelayErrorHandler(context.Background(), resp, false)

	require.NotNil(t, newAPIError)
	require.NotContains(t, logBuffer.String(), "[truncated")
	require.Contains(t, logBuffer.String(), body)
}

func TestRelayErrorHandlerParsesTrailingSSEError(t *testing.T) {
	// 真实上游（天巡）的 400 报文：标准错误头后面直接拼了一条 SSE 事件。
	body := `{"error": {"message": "Invalid request", "type": "invalid_request_error", "code": "invalid_request"}}` +
		`data: {"error": {"message": "上游在 0s 内没有返回任何内容，本次请求已中止（模型 deepseek-v4.1-flash）。可直接重试", "type": "upstream_timeout", "code": "first_content_timeout", "retry_after": 1}}`
	resp := &http.Response{
		StatusCode: http.StatusBadRequest,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	newAPIError := RelayErrorHandler(context.Background(), resp, false)

	require.NotNil(t, newAPIError)
	require.Equal(t, http.StatusBadRequest, newAPIError.StatusCode)
	require.Equal(t, types.ErrorCode("first_content_timeout"), newAPIError.GetErrorCode())
	require.Contains(t, newAPIError.Error(), "可直接重试")
	require.True(t, types.IsForceRetry(newAPIError))
}

func TestRelayErrorHandlerKeepsSSEErrorWithoutRetryHint(t *testing.T) {
	body := `{"error": {"message": "Invalid request", "type": "invalid_request_error"}}` +
		`data: {"error": {"message": "模型不存在", "type": "invalid_request_error", "code": "model_not_found"}}`
	resp := &http.Response{
		StatusCode: http.StatusBadRequest,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	newAPIError := RelayErrorHandler(context.Background(), resp, false)

	require.NotNil(t, newAPIError)
	require.Equal(t, types.ErrorCode("model_not_found"), newAPIError.GetErrorCode())
	require.Equal(t, "模型不存在", newAPIError.Error())
	require.False(t, types.IsForceRetry(newAPIError))
}

func TestParseSSEErrorPayload(t *testing.T) {
	testCases := []struct {
		name      string
		body      string
		wantOK    bool
		transient bool
	}{
		{
			name:      "timeout error is transient",
			body:      `xxdata: {"error":{"message":"上游超时，可直接重试","type":"upstream_timeout","code":"first_content_timeout"}}`,
			wantOK:    true,
			transient: true,
		},
		{
			name:   "plain JSON without SSE",
			body:   `{"error":{"message":"Invalid request","type":"invalid_request_error"}}`,
			wantOK: false,
		},
		{
			name:   "data payload is not JSON",
			body:   `xxdata: [DONE]`,
			wantOK: false,
		},
		{
			name:   "data payload without message",
			body:   `xxdata: {"error":{"type":"upstream_timeout"}}`,
			wantOK: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, reason, ok := parseSSEErrorPayload([]byte(tc.body))
			require.Equal(t, tc.wantOK, ok)
			if !tc.wantOK {
				require.NotEmpty(t, reason)
				return
			}
			require.Empty(t, reason)
			require.Equal(t, tc.transient, got.Transient)
		})
	}
}

func TestDecideRelayRetryRetriesTransientUpstreamError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	// 上游用 400 表达瞬时故障时，状态码本身在不可重试区间，但语义应当重试。
	transient := types.NewOpenAIError(errors.New("上游超时，可直接重试"),
		types.ErrorCodeBadResponseStatusCode, http.StatusBadRequest, types.ErrOptionWithForceRetry())
	require.Equal(t, "retry", DecideRelayRetry(c, transient, 1).Action)

	plain := types.NewOpenAIError(errors.New("Invalid request"),
		types.ErrorCodeBadResponseStatusCode, http.StatusBadRequest)
	require.Equal(t, "stop", DecideRelayRetry(c, plain, 1).Action)
}

func withDebugEnabled(t *testing.T, enabled bool) {
	t.Helper()

	oldDebug := common.DebugEnabled
	common.DebugEnabled = enabled
	t.Cleanup(func() {
		common.DebugEnabled = oldDebug
	})
}
