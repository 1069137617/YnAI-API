package relay

import (
	"net/http"
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 参数覆盖失败时：若请求自身的值使原本有效的条件不再成立，算请求错误；
// 若规则本身无效、会让该渠道的所有请求都失败，
// 则算渠道错误。
func TestParamOverrideFailureClassification(t *testing.T) {
	condition := func(mode string, value any) map[string]any {
		return map[string]any{"operations": []any{map[string]any{
			"path": "max_tokens", "mode": "set", "value": 512,
			"conditions": []any{map[string]any{"path": "temperature", "mode": mode, "value": value}},
		}}}
	}
	for _, tc := range []struct {
		name     string
		body     string
		override map[string]any
		code     types.ErrorCode
		status   int
		source   string
	}{
		{name: "numeric rule meets a string request value", body: `{"temperature":"hot"}`, override: condition("gt", 1), code: types.ErrorCodeInvalidRequest, status: http.StatusBadRequest, source: "local"},
		{name: "equality rule meets a request value of another type", body: `{"temperature":"1"}`, override: condition("full", 1), code: types.ErrorCodeInvalidRequest, status: http.StatusBadRequest, source: "local"},
		{name: "numeric rule with a non-numeric rule value", body: `{"temperature":2}`, override: condition("gt", "1"), code: types.ErrorCodeChannelParamOverrideInvalid, status: http.StatusInternalServerError, source: "channel"},
		{name: "unsupported comparison mode", body: `{"temperature":2}`, override: condition("between", 1), code: types.ErrorCodeChannelParamOverrideInvalid, status: http.StatusInternalServerError, source: "channel"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := relaycommon.ApplyParamOverride([]byte(tc.body), tc.override, nil)
			require.Error(t, err)

			apiErr := newAPIErrorFromParamOverride(err)

			assert.Equal(t, tc.code, apiErr.GetErrorCode())
			assert.Equal(t, tc.status, apiErr.StatusCode)
			assert.Equal(t, tc.source, service.RelayErrorSource(apiErr))
		})
	}
}
