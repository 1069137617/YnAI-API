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
	"math"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/tokenkit"
)

// appendReasoningTokensLogInfo 把思考 Token 写进日志的 other，只供日志详情展示，
// 不参与任何计费。上游回传了 reasoning_tokens 就用它的原值；上游没回传但这条
// 响应里能看到思考正文时，用本地分词器估算一个近似值，并单独打成
// reasoning_tokens_local，让前端能标明「本地估算」。
func appendReasoningTokensLogInfo(other *model.LogOther, usage *dto.Usage, info *relaycommon.RelayInfo) {
	if other == nil {
		return
	}
	completionTokens := 0
	reasoningTokens := 0
	if usage != nil {
		completionTokens = usage.CompletionTokens
		reasoningTokens = usage.CompletionTokenDetails.ReasoningTokens
		if reasoningTokens <= 0 {
			// 上游按 Anthropic/Gemini 语义报价时，明细在规范化后的用量里。
			if canonical, ok := usageFromBillingUsage(usage); ok {
				reasoningTokens = canonical.CompletionTokenDetails.ReasoningTokens
			}
		}
	}
	if reasoningTokens > 0 {
		// 思考 Token 是输出 Token 的子集，异常上游报超过输出量时按输出量封顶。
		other.SetPublic("reasoning_tokens", clampToCompletion(reasoningTokens, completionTokens))
		return
	}
	if estimate := estimateReasoningTokens(info, completionTokens); estimate > 0 {
		other.SetPublic("reasoning_tokens_local", estimate)
	}
}

// estimateReasoningTokens 用观察到的思考正文估算 Token 数。样本只留前 32KB，
// 超出部分按「总字符数 / 样本字符数」线性外推；没有可见思考正文时返回 0，
// 宁可整条不显示，也不凭输出 Token 反推一个假数字。
func estimateReasoningTokens(info *relaycommon.RelayInfo, completionTokens int) int {
	if info == nil {
		return 0
	}
	sample := info.ReasoningText.Text()
	if strings.TrimSpace(sample) == "" {
		return 0
	}
	estimate := tokenkit.Count(info.GetUpstreamModelName(), sample)
	if estimate <= 0 {
		return 0
	}
	// tokenkit 对没识别出家族的模型（DeepSeek、GLM 这类）只按「词」估算，一长串
	// 英文会被算成几个 Token。再叠一条「每 4 字节约 1 Token」的粗估取较大者：
	// 英文长文本不再塌陷，中文按字符估算本来就更准，不会被这条压低。
	if rough := (len(sample) + 3) / 4; rough > estimate {
		estimate = rough
	}
	sampledChars := utf8.RuneCountInString(sample)
	totalChars := info.ReasoningText.Chars()
	if sampledChars > 0 && totalChars > sampledChars {
		estimate = int(math.Round(float64(estimate) * float64(totalChars) / float64(sampledChars)))
	}
	return clampToCompletion(estimate, completionTokens)
}

// clampToCompletion 把思考 Token 限制在输出 Token 以内。completionTokens 为 0
// 说明上游没给输出量，此时不设上限，只挡掉非正数。
func clampToCompletion(reasoningTokens, completionTokens int) int {
	if reasoningTokens <= 0 {
		return 0
	}
	if completionTokens > 0 && reasoningTokens > completionTokens {
		return completionTokens
	}
	return reasoningTokens
}
