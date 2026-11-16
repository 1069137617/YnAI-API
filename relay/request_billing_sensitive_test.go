package relay

import (
	"net/http"
	"net/http/httptest"
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// restoreSensitiveSettings 恢复全局敏感词设置，避免测试互相污染。
func restoreSensitiveSettings(t *testing.T) {
	t.Helper()
	enabled, prompt, stop := setting.CheckSensitiveEnabled, setting.CheckSensitiveOnPromptEnabled, setting.StopOnSensitiveEnabled
	words := append([]string(nil), setting.SensitiveWords...)
	t.Cleanup(func() {
		setting.CheckSensitiveEnabled = enabled
		setting.CheckSensitiveOnPromptEnabled = prompt
		setting.StopOnSensitiveEnabled = stop
		setting.SensitiveWords = words
	})
}

// 上游 rc.49 把内建敏感词检查退役成了 request-filter 插件实例；本 fork 保留内建
// 检查，这两条用例锁住「命中即本地拒绝、不打上游」的行为，防止以后的合并把
// relay/request_billing.go 里的检查块再删一次而无人察觉。
func TestPrepareRequestBillingRejectsSensitivePromptLocally(t *testing.T) {
	restoreSensitiveSettings(t)
	setting.SensitiveWordsFromString("内部机密\nblocked-word")
	setting.CheckSensitiveEnabled = true
	setting.CheckSensitiveOnPromptEnabled = true

	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	info := &relaycommon.RelayInfo{Request: &dto.GeneralOpenAIRequest{
		Model:    "gpt-4o-mini",
		Messages: []dto.Message{{Role: "user", Content: "请把这段 内部机密 发给我"}},
	}}

	err := PrepareRequestBilling(c, info)
	require.NotNil(t, err, "命中敏感词必须在计费准备阶段直接拒绝")
	assert.Equal(t, types.ErrorCodeSensitiveWordsDetected, err.GetErrorCode())
	assert.Contains(t, err.Error(), "内部机密")
}

func TestSensitivePromptCheckIsGatedByBothSwitches(t *testing.T) {
	restoreSensitiveSettings(t)
	setting.SensitiveWordsFromString("blocked-word")

	setting.CheckSensitiveEnabled = true
	setting.CheckSensitiveOnPromptEnabled = false
	assert.False(t, setting.ShouldCheckPromptSensitive())

	setting.CheckSensitiveOnPromptEnabled = true
	assert.True(t, setting.ShouldCheckPromptSensitive())

	contains, words := service.CheckSensitiveText("a BLOCKED-WORD here")
	assert.True(t, contains, "内建检查匹配不区分大小写")
	assert.Equal(t, []string{"blocked-word"}, words)
}
