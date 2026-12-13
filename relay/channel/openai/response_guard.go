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
package openai

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
)

const (
	thinkingOpenTag  = "<thinking>"
	thinkingCloseTag = "</thinking>"
	// guardSampleLimit 流式样本在内存里累积的上限（字节）。统计表样本列本身只留
	// 2000 字节，多留一截是为了让截断落在完整语义之后，够看清上游到底吐了什么。
	guardSampleLimit = 4096
)

// responseGuardEnabled 报告当前渠道是否要矫正「思考被写进正文」的响应。
func responseGuardEnabled(info *relaycommon.RelayInfo) bool {
	return info != nil && info.HasChannelMeta() && info.ChannelSetting.ThinkingLeakStrip()
}

// guardStreamResponse 对一帧流式响应做思考泄漏矫正。判定只看首个非空正文
// delta，且必须同时满足「正文以 <thinking> 开头」与「本条响应还没给过非空
// reasoning」；命中后把该帧及其后所有帧的 <thinking>/</thinking> 标签剥掉，
// 正文其余内容原样保留。返回是否改动了正文。
func guardStreamResponse(info *relaycommon.RelayInfo, resp *dto.ChatCompletionsStreamResponse) bool {
	if !responseGuardEnabled(info) || resp == nil {
		return false
	}
	changed := false
	for i := range resp.Choices {
		delta := &resp.Choices[i].Delta
		if strings.TrimSpace(delta.GetReasoningContent()) != "" {
			info.ResponseGuard.SawReasoning = true
		}
		content := delta.GetContentString()
		if content == "" {
			continue
		}
		if !info.ResponseGuard.Decided {
			info.ResponseGuard.Decided = true
			if info.ResponseGuard.SawReasoning {
				continue
			}
			if !strings.HasPrefix(strings.TrimLeft(content, " \t\r\n"), thinkingOpenTag) {
				continue
			}
			info.ResponseGuard.Leaking = true
			// 样本取触发判定的这一帧原文，流式场景下就是「<thinking> 开头的首帧」。
			service.RecordChannelAnomaly(info.ChannelMeta.ChannelId, service.ChannelAnomalyThinkingLeak, content)
		}
		if !info.ResponseGuard.Leaking {
			continue
		}
		// 流式正文分散在很多帧里，累积原文供收尾时覆盖统计表的样本。
		if len(info.ResponseGuard.SampleBuf) < guardSampleLimit {
			info.ResponseGuard.SampleBuf += content
		}
		stripped, removed := stripThinkingTags(content, &info.ResponseGuard.Carry)
		info.ResponseGuard.Hits += removed
		if stripped != content {
			delta.SetContentString(stripped)
			changed = true
		}
	}
	return changed
}

// finishStreamGuard 在流结束时把累积到的原文写回统计行的样本列。触发判定的
// 首帧往往只有「<thinking>」本身，没有诊断价值；计数已在判定时记过，这里只
// 覆盖样本，不重复计数。必须在 flushStreamGuard 之前调用（后者会清掉 Leaking）。
func finishStreamGuard(info *relaycommon.RelayInfo) {
	if info == nil || !info.HasChannelMeta() {
		return
	}
	if !info.ResponseGuard.Leaking || info.ResponseGuard.SampleSent {
		return
	}
	info.ResponseGuard.SampleSent = true
	if info.ResponseGuard.SampleBuf == "" {
		return
	}
	service.UpdateChannelAnomalySample(info.ChannelMeta.ChannelId, service.ChannelAnomalyThinkingLeak, info.ResponseGuard.SampleBuf)
}

// guardResponseMessage 对非流式响应做同一套矫正，返回是否改动了正文。
func guardResponseMessage(info *relaycommon.RelayInfo, msg *dto.Message) bool {
	if !responseGuardEnabled(info) || msg == nil {
		return false
	}
	if strings.TrimSpace(msg.GetReasoningContent()) != "" {
		return false
	}
	content := msg.StringContent()
	if !strings.HasPrefix(strings.TrimLeft(content, " \t\r\n"), thinkingOpenTag) {
		return false
	}
	carry := ""
	stripped, removed := stripThinkingTags(content, &carry)
	stripped += carry
	if removed == 0 {
		return false
	}
	msg.SetStringContent(stripped)
	info.ResponseGuard.Hits += removed
	service.RecordChannelAnomaly(info.ChannelMeta.ChannelId, service.ChannelAnomalyThinkingLeak, content)
	return true
}

// flushStreamGuard 把流结束时仍扣在 carry 里的半截标签补回最后一帧。流末尾的
// 正文如果正好断在标签中间（例如 "<thin"），仅靠 stripThinkingTags 无法判断，
// 必须在收尾时补发，否则会丢字。最后一帧没有 choices（只有 usage）时放弃这几个
// 字符，避免额外拼一帧。
func flushStreamGuard(info *relaycommon.RelayInfo, data string) string {
	if info == nil || info.ResponseGuard.Carry == "" {
		return data
	}
	carry := info.ResponseGuard.Carry
	info.ResponseGuard.Carry = ""
	var resp dto.ChatCompletionsStreamResponse
	if err := common.UnmarshalJsonStr(data, &resp); err != nil || len(resp.Choices) == 0 {
		return data
	}
	for i := range resp.Choices {
		resp.Choices[i].Delta.SetContentString(resp.Choices[i].Delta.GetContentString() + carry)
	}
	out, err := common.Marshal(resp)
	if err != nil {
		return data
	}
	// 这一帧已经补过字，后续不要再被当成未处理的正文扣留。
	info.ResponseGuard.Leaking = false
	return string(out)
}

// stripThinkingTags 去掉正文里的 <thinking> 与 </thinking> 标签。标签可能被切在
// 两个 delta 之间（实测 "</thinking" 与 ">" 分属两帧），暂时无法判断的前缀存进
// carry，等下一次调用拼回来再处理。返回清理后的正文与被去掉的标签个数。
func stripThinkingTags(text string, carry *string) (string, int) {
	if carry != nil && *carry != "" {
		text = *carry + text
		*carry = ""
	}
	var b strings.Builder
	removed := 0
	for i := 0; i < len(text); {
		next := strings.IndexByte(text[i:], '<')
		if next < 0 {
			b.WriteString(text[i:])
			break
		}
		b.WriteString(text[i : i+next])
		i += next
		rest := text[i:]
		if strings.HasPrefix(rest, thinkingOpenTag) {
			i += len(thinkingOpenTag)
			removed++
			continue
		}
		if strings.HasPrefix(rest, thinkingCloseTag) {
			i += len(thinkingCloseTag)
			removed++
			continue
		}
		if isThinkingTagPrefix(rest) {
			if carry != nil {
				*carry = rest
			}
			break
		}
		b.WriteByte('<')
		i++
	}
	return b.String(), removed
}

// isThinkingTagPrefix 报告 s 是否只是某个标签的开头，还没收全。
func isThinkingTagPrefix(s string) bool {
	if len(s) >= len(thinkingCloseTag) {
		return false
	}
	return strings.HasPrefix(thinkingOpenTag, s) || strings.HasPrefix(thinkingCloseTag, s)
}
