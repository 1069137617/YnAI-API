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
	// guardSampleLimit 流式样本在内存里累积的上限（字节），与逐条样本表的上限
	// 共用同一个值；聚合表的最近样本列仍只留 2000 字节。上限要能覆盖完整正文，
	// 否则流尾的 </thinking> 和真正回答的开头会被截掉，没法据此判断上游格式。
	guardSampleLimit = service.ChannelAnomalySampleBytes
)

// responseGuardEnabled 报告当前渠道是否要矫正「思考被写进正文」的响应。
func responseGuardEnabled(info *relaycommon.RelayInfo) bool {
	return info != nil && info.HasChannelMeta() &&
		(info.ChannelSetting.ThinkingLeakStrip() || info.ChannelSetting.ThinkingLeakToReasoning())
}

// guardStreamResponse 对一帧流式响应做思考泄漏矫正。判定只看首个非空正文
// delta，且必须同时满足「正文以 <thinking> 开头」与「本条响应还没给过非空
// reasoning」；命中后：strip 模式把该帧及其后所有帧的 <thinking>/</thinking>
// 标签剥掉、正文其余内容原样保留；to_reasoning 模式把 <thinking> 块内的文字
// 移入 reasoning_content，content 只留块外文字。返回是否改动了这一帧。
func guardStreamResponse(info *relaycommon.RelayInfo, resp *dto.ChatCompletionsStreamResponse) bool {
	if !responseGuardEnabled(info) || resp == nil {
		return false
	}
	toReasoning := info.ChannelSetting.ThinkingLeakToReasoning()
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
		if toReasoning {
			// 判定帧在 <thinking> 前可能带空白，这部分不是回答，丢掉。
			if info.ResponseGuard.Hits == 0 && !info.ResponseGuard.InThinking {
				content = strings.TrimLeft(content, " \t\r\n")
			}
			reasoning, answer, removed, sawClose := splitLeakedThinking(content, &info.ResponseGuard.Carry, &info.ResponseGuard.InThinking)
			info.ResponseGuard.Hits += removed
			if sawClose {
				info.ResponseGuard.SawThinkingClose = true
			}
			if reasoning != "" {
				delta.SetReasoningContent(delta.GetReasoningContent() + reasoning)
				delta.Reasoning = nil
			}
			if answer != delta.GetContentString() {
				delta.SetContentString(answer)
				changed = true
			}
			continue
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

// finishStreamGuard 在流结束时补全样本：把累积到的原文覆盖到聚合表的最近
// 样本列，并在逐条样本表追加一行。触发判定的首帧往往只有「<thinking>」本身，
// 没有诊断价值；计数已在判定时记过，这里只补样本，不重复计数。调用方必须让
// 最后一帧先过 guardStreamResponse 再调用本函数，否则样本会缺最后一帧。
func finishStreamGuard(info *relaycommon.RelayInfo) {
	if info == nil || !info.HasChannelMeta() {
		return
	}
	if info.ChannelSetting.ThinkingLeakToReasoning() && info.ResponseGuard.Leaking && !info.ResponseGuard.SawThinkingClose {
		common.SysLog(common.LogText("thinking leak ended without closing tag, channel=%d", info.ChannelMeta.ChannelId))
	}
	if !info.ResponseGuard.Leaking || info.ResponseGuard.SampleSent {
		return
	}
	info.ResponseGuard.SampleSent = true
	if info.ResponseGuard.SampleBuf == "" {
		return
	}
	service.FinishChannelAnomalySample(
		info.ChannelMeta.ChannelId,
		service.ChannelAnomalyThinkingLeak,
		info.ResponseGuard.SampleBuf,
		info.RequestId,
		info.UserId,
		info.UpstreamModelName,
	)
}

// guardResponseMessage 对非流式响应做同一套矫正，返回是否改动了响应。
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
	var removed int
	if info.ChannelSetting.ThinkingLeakToReasoning() {
		carry := ""
		inThinking := false
		reasoning, answer, tags, sawClose := splitLeakedThinking(strings.TrimLeft(content, " \t\r\n"), &carry, &inThinking)
		removed = tags
		if removed == 0 {
			return false
		}
		// 非流式响应已经完整，末尾残留的半截标签前缀按普通文本归位，不能丢字。
		if carry != "" {
			if inThinking {
				reasoning += carry
			} else {
				answer += carry
			}
		}
		if reasoning != "" {
			msg.ReasoningContent = &reasoning
			msg.Reasoning = nil
		}
		msg.SetStringContent(answer)
		info.ResponseGuard.SawThinkingClose = sawClose
		if !sawClose {
			common.SysLog(common.LogText("thinking leak ended without closing tag, channel=%d", info.ChannelMeta.ChannelId))
		}
	} else {
		carry := ""
		stripped, tags := stripThinkingTags(content, &carry)
		stripped += carry
		removed = tags
		if removed == 0 {
			return false
		}
		msg.SetStringContent(stripped)
	}
	info.ResponseGuard.Hits += removed
	service.RecordChannelAnomaly(info.ChannelMeta.ChannelId, service.ChannelAnomalyThinkingLeak, content)
	service.FinishChannelAnomalySample(
		info.ChannelMeta.ChannelId,
		service.ChannelAnomalyThinkingLeak,
		content,
		info.RequestId,
		info.UserId,
		info.UpstreamModelName,
	)
	return true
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

// splitLeakedThinking 把泄漏进正文的一帧文本按 <thinking>/</thinking> 标签分成
// 思考与回答两段。inThinking 是进入本帧前是否已在思考块内；carry 暂存帧尾
// 被截断的标签前缀，等下一帧拼回来再判断。返回思考文本、回答文本、去掉的
// 标签个数，以及本帧是否出现了闭合标签。
func splitLeakedThinking(text string, carry *string, inThinking *bool) (reasoning string, answer string, removed int, sawClose bool) {
	if carry != nil && *carry != "" {
		text = *carry + text
		*carry = ""
	}
	var reasoningBuilder strings.Builder
	var answerBuilder strings.Builder
	for i := 0; i < len(text); {
		if text[i] != '<' {
			next := strings.IndexByte(text[i:], '<')
			if next < 0 {
				next = len(text) - i
			}
			segment := text[i : i+next]
			if *inThinking {
				reasoningBuilder.WriteString(segment)
			} else {
				answerBuilder.WriteString(segment)
			}
			i += next
			continue
		}
		rest := text[i:]
		if strings.HasPrefix(rest, thinkingOpenTag) {
			*inThinking = true
			removed++
			i += len(thinkingOpenTag)
			continue
		}
		if strings.HasPrefix(rest, thinkingCloseTag) {
			*inThinking = false
			removed++
			sawClose = true
			i += len(thinkingCloseTag)
			continue
		}
		if isThinkingTagPrefix(rest) {
			if carry != nil {
				*carry = rest
			}
			break
		}
		if *inThinking {
			reasoningBuilder.WriteByte('<')
		} else {
			answerBuilder.WriteByte('<')
		}
		i++
	}
	return reasoningBuilder.String(), answerBuilder.String(), removed, sawClose
}

// isThinkingTagPrefix 报告 s 是否只是某个标签的开头，还没收全。
func isThinkingTagPrefix(s string) bool {
	if len(s) >= len(thinkingCloseTag) {
		return false
	}
	return strings.HasPrefix(thinkingOpenTag, s) || strings.HasPrefix(thinkingCloseTag, s)
}
