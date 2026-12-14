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
package service

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newReasoningInfo 造一个带上游模型名的 RelayInfo。渠道元信息是嵌入指针，
// 结算路径读模型名要先把它填上。
func newReasoningInfo(model string) *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: model}}
}

func TestAppendReasoningTokensLogInfoUsesUpstreamCount(t *testing.T) {
	other := model.NewLogOther()
	info := newReasoningInfo("deepseek-v4.1-flash")
	// 上游已经报了计数，本地样本再长也不能覆盖它。
	info.ReasoningText.Observe(strings.Repeat("思考正文", 50))
	usage := &dto.Usage{
		CompletionTokens:       120,
		CompletionTokenDetails: dto.OutputTokenDetails{ReasoningTokens: 90},
	}

	appendReasoningTokensLogInfo(other, usage, info)

	snapshot := other.Snapshot()
	assert.Equal(t, 90, snapshot["reasoning_tokens"])
	assert.NotContains(t, snapshot, "reasoning_tokens_local")
}

func TestAppendReasoningTokensLogInfoEstimatesFromObservedText(t *testing.T) {
	other := model.NewLogOther()
	info := newReasoningInfo("deepseek-v4.1-flash")
	info.ReasoningText.Observe(strings.Repeat("先想清楚再回答。", 20))
	usage := &dto.Usage{CompletionTokens: 400}

	appendReasoningTokensLogInfo(other, usage, info)

	snapshot := other.Snapshot()
	estimate, ok := snapshot["reasoning_tokens_local"].(int)
	require.True(t, ok, "expected a local reasoning token estimate")
	assert.Positive(t, estimate)
	assert.LessOrEqual(t, estimate, 400)
	assert.NotContains(t, snapshot, "reasoning_tokens")
}

func TestAppendReasoningTokensLogInfoSkipsWithoutEvidence(t *testing.T) {
	other := model.NewLogOther()

	// 上游没报计数、网关也没看到思考正文：整条字段都不写，前端不显示 0。
	appendReasoningTokensLogInfo(other, &dto.Usage{CompletionTokens: 500}, &relaycommon.RelayInfo{})
	assert.Empty(t, other.Snapshot())

	// 连 usage 都没有时同样不能凭空造数。
	other = model.NewLogOther()
	appendReasoningTokensLogInfo(other, nil, &relaycommon.RelayInfo{})
	assert.Empty(t, other.Snapshot())
}

func TestEstimateReasoningTokensClampsAndScalesLongText(t *testing.T) {
	// 输出 Token 只有 10 个时，思考估算也必须被压到 10，不能超过输出量。
	info := newReasoningInfo("deepseek-v4.1-flash")
	info.ReasoningText.Observe(strings.Repeat("a", 2000))
	assert.Equal(t, 10, estimateReasoningTokens(info, 10))

	// 正文超过 32KB 样本上限后按字符比例外推：10 万个英文字符约 2.5 万 Token，
	// 只按截断样本估算会明显偏小。
	long := newReasoningInfo("deepseek-v4.1-flash")
	long.ReasoningText.Observe(strings.Repeat("a", 100000))
	assert.Greater(t, estimateReasoningTokens(long, 0), 15000)
}

func TestResponsesAccumulatorObservesReasoningDelta(t *testing.T) {
	info := newReasoningInfo("gpt-6.2-sol")
	accumulator := NewResponsesUsageAccumulator(info)

	accumulator.Observe(&dto.ResponsesStreamResponse{Type: "response.reasoning_text.delta", Delta: "先算 9.11"}, nil)
	accumulator.Observe(&dto.ResponsesStreamResponse{Type: "response.reasoning_summary_text.delta", Delta: "再比 9.9"}, nil)
	// 普通正文不属于思考，不能混进样本。
	accumulator.Observe(&dto.ResponsesStreamResponse{Type: "response.output_text.delta", Delta: "9.9 更大"}, nil)

	assert.Equal(t, "先算 9.11再比 9.9", info.ReasoningText.Text())
}
