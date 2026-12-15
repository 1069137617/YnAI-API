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
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 以下 delta 序列取自 2026-12-11 一次真实会话（渠道把思考写进正文的 8 步之一），
// 保留原始切分：注意 "</thinking" 与 ">" 分属两帧。

func guardInfo(mode string) *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
		ChannelId:      31,
		ChannelSetting: dto.ChannelSettings{ThinkingNormalize: mode},
	}}
}

func guardChunk(content string) *dto.ChatCompletionsStreamResponse {
	return &dto.ChatCompletionsStreamResponse{Choices: []dto.ChatCompletionsStreamResponseChoice{{
		Delta: dto.ChatCompletionsStreamResponseChoiceDelta{Content: &content},
	}}}
}

func guardChunkWithReasoning(reasoning string) *dto.ChatCompletionsStreamResponse {
	return &dto.ChatCompletionsStreamResponse{Choices: []dto.ChatCompletionsStreamResponseChoice{{
		Delta: dto.ChatCompletionsStreamResponseChoiceDelta{ReasoningContent: &reasoning},
	}}}
}

func guardFeed(info *relaycommon.RelayInfo, chunks ...*dto.ChatCompletionsStreamResponse) string {
	var b strings.Builder
	for _, chunk := range chunks {
		guardStreamResponse(info, chunk)
		b.WriteString(chunk.Choices[0].Delta.GetContentString())
	}
	return b.String()
}

// guardFeedAll 逐帧喂给 guard，并汇总客户端最终看到的 content 与 reasoning_content。
func guardFeedAll(info *relaycommon.RelayInfo, chunks ...*dto.ChatCompletionsStreamResponse) (string, string) {
	var content, reasoning strings.Builder
	for _, chunk := range chunks {
		guardStreamResponse(info, chunk)
		if len(chunk.Choices) == 0 {
			continue
		}
		content.WriteString(chunk.Choices[0].Delta.GetContentString())
		reasoning.WriteString(chunk.Choices[0].Delta.GetReasoningContent())
	}
	return content.String(), reasoning.String()
}

// 渠道没开矫正时，任何响应都必须原样通过。
func TestGuardStreamResponseDisabledKeepsContent(t *testing.T) {
	info := guardInfo("")
	chunk := guardChunk("<thinking>Now")
	assert.False(t, guardStreamResponse(info, chunk))
	assert.Equal(t, "<thinking>Now", chunk.Choices[0].Delta.GetContentString())
	assert.False(t, info.ResponseGuard.Leaking)
}

// 正常响应（思考走 reasoning_content）不能被误改。
func TestGuardStreamResponseKeepsNormalAnswer(t *testing.T) {
	info := guardInfo("strip")
	assert.False(t, guardStreamResponse(info, guardChunkWithReasoning("let me think")))
	assert.False(t, guardStreamResponse(info, guardChunk("这是正文，提到 <thinking> 也不会被剥")))

	chunk := guardChunk("这是正文，提到 <thinking> 也不会被剥")
	assert.Equal(t, "这是正文，提到 <thinking> 也不会被剥", chunk.Choices[0].Delta.GetContentString())
	assert.False(t, info.ResponseGuard.Leaking)
	assert.Zero(t, info.ResponseGuard.Hits)
}

// 思考被写进正文时，开标签与闭标签都要剥掉，正文其余部分保持原样。
func TestGuardStreamResponseStripsThinkingTags(t *testing.T) {
	info := guardInfo("strip")
	got := guardFeed(info,
		guardChunk("<thinking>"),
		guardChunk("Now I have"),
		guardChunk("</thinking>"),
		guardChunk(" done"),
	)
	assert.Equal(t, "Now I have done", got)
	assert.True(t, info.ResponseGuard.Leaking)
	assert.Equal(t, 2, info.ResponseGuard.Hits)
}

// 闭标签被切在两帧之间时，前一帧的半截标签必须扣住，拼回来再剥。
func TestGuardStreamResponseHandlesTagSplitAcrossDeltas(t *testing.T) {
	info := guardInfo("strip")
	got := guardFeed(info,
		guardChunk("<thinking>"),
		guardChunk("Now"),
		guardChunk("</thinking"),
		guardChunk(">"),
		guardChunk("\nHello"),
	)
	assert.Equal(t, "Now\nHello", got)
	assert.Equal(t, 2, info.ResponseGuard.Hits)
	assert.Empty(t, info.ResponseGuard.Carry)
}

// 真实样本里的空块 "<thinking> </thinking>" 后再开一个标签。
func TestGuardStreamResponseStripsEmptyPair(t *testing.T) {
	info := guardInfo("strip")
	got := guardFeed(info,
		guardChunk("<thinking>"),
		guardChunk(" "),
		guardChunk("</thinking"),
		guardChunk(">\n"),
		guardChunk("<thinking>"),
		guardChunk("Everything's confirmed"),
	)
	assert.Equal(t, " \nEverything's confirmed", got)
	assert.Equal(t, 3, info.ResponseGuard.Hits)
}

// 非流式响应走同一套判据。
func TestGuardResponseMessageStripsThinkingTags(t *testing.T) {
	info := guardInfo("strip")
	msg := &dto.Message{Role: "assistant", Content: "<thinking>plan</thinking>最终答案"}
	assert.True(t, guardResponseMessage(info, msg))
	assert.Equal(t, "plan最终答案", msg.StringContent())
	assert.Equal(t, 2, info.ResponseGuard.Hits)

	normal := &dto.Message{Role: "assistant", Content: "普通回答"}
	assert.False(t, guardResponseMessage(info, normal))
	assert.Equal(t, "普通回答", normal.StringContent())
}

// 流式样本必须跨帧累积：判定帧只有「<thinking>」本身，收尾时才有诊断价值。
func TestGuardStreamResponseAccumulatesSampleAcrossChunks(t *testing.T) {
	info := guardInfo("strip")
	guardFeed(info,
		guardChunk("<thinking>"),
		guardChunk("先确认用户要的是网关侧矫正"),
		guardChunk("</thinking>最终答案"),
	)
	assert.Equal(t, "<thinking>先确认用户要的是网关侧矫正</thinking>最终答案", info.ResponseGuard.SampleBuf)

	finishStreamGuard(info)
	assert.True(t, info.ResponseGuard.SampleSent)
	assert.Equal(t, "<thinking>先确认用户要的是网关侧矫正</thinking>最终答案", info.ResponseGuard.SampleBuf)
}

// to_reasoning：块内思考移到 reasoning_content，块外正文留在 content。
func TestGuardStreamResponseToReasoningMovesThinking(t *testing.T) {
	info := guardInfo("to_reasoning")
	content, reasoning := guardFeedAll(info,
		guardChunk("<thinking>"),
		guardChunk("先想"),
		guardChunk("</thinking>"),
		guardChunk("最终答案"),
	)
	assert.Equal(t, "最终答案", content)
	assert.Equal(t, "先想", reasoning)
	assert.Equal(t, 2, info.ResponseGuard.Hits)
	assert.True(t, info.ResponseGuard.SawThinkingClose)
	assert.Empty(t, info.ResponseGuard.Carry)
}

// to_reasoning：多段思考块、被切在两帧之间的闭标签都要正确归位。
func TestGuardStreamResponseToReasoningHandlesSplitTagAndMultipleBlocks(t *testing.T) {
	info := guardInfo("to_reasoning")
	content, reasoning := guardFeedAll(info,
		guardChunk("<thinking>"),
		guardChunk("甲"),
		guardChunk("</thinking"),
		guardChunk(">"),
		guardChunk("\n"),
		guardChunk("<thinking>"),
		guardChunk("乙"),
		guardChunk("</thinking>"),
		guardChunk("\n最终答案"),
	)
	assert.Equal(t, "\n\n最终答案", content)
	assert.Equal(t, "甲乙", reasoning)
	assert.Equal(t, 4, info.ResponseGuard.Hits)
	assert.True(t, info.ResponseGuard.SawThinkingClose)
}

// to_reasoning：流结束仍没有闭标签时，文字全部留在 reasoning_content，不当回答下发。
func TestGuardStreamResponseToReasoningUnclosedKeepsTextInReasoning(t *testing.T) {
	info := guardInfo("to_reasoning")
	content, reasoning := guardFeedAll(info,
		guardChunk("<thinking>"),
		guardChunk("只有思考"),
	)
	assert.Empty(t, content)
	assert.Equal(t, "只有思考", reasoning)
	assert.False(t, info.ResponseGuard.SawThinkingClose)
	finishStreamGuard(info)
	assert.True(t, info.ResponseGuard.SampleSent)
}

// 非流式 to_reasoning：思考归入 reasoning_content，content 只剩最终答案。
func TestGuardResponseMessageToReasoning(t *testing.T) {
	info := guardInfo("to_reasoning")
	msg := &dto.Message{Role: "assistant", Content: "<thinking>先想</thinking>最终答案"}
	assert.True(t, guardResponseMessage(info, msg))
	assert.Equal(t, "最终答案", msg.StringContent())
	require.NotNil(t, msg.ReasoningContent)
	assert.Equal(t, "先想", *msg.ReasoningContent)
	assert.Nil(t, msg.Reasoning)
	assert.Equal(t, 2, info.ResponseGuard.Hits)
}

// 非流式 to_reasoning：没有闭标签时同样不把思考当回答。
func TestGuardResponseMessageToReasoningUnclosed(t *testing.T) {
	info := guardInfo("to_reasoning")
	msg := &dto.Message{Role: "assistant", Content: "<thinking>只有思考"}
	assert.True(t, guardResponseMessage(info, msg))
	assert.Equal(t, "", msg.StringContent())
	require.NotNil(t, msg.ReasoningContent)
	assert.Equal(t, "只有思考", *msg.ReasoningContent)
	assert.Equal(t, 1, info.ResponseGuard.Hits)
	assert.False(t, info.ResponseGuard.SawThinkingClose)
}
