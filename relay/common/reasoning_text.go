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
package common

import (
	"unicode/utf8"
)

// reasoningTextSampleLimit 是本地估算思考 Token 时保留的思考正文上限（字节）。
// 思考正文只用来按字符比例估算，留前 32KB 足够代表用词分布，长思考也不会
// 把每条并发流的内存顶起来。
const reasoningTextSampleLimit = 32 << 10

// ReasoningTextSample 累积本轮响应里上游返回的思考正文，供「上游没回传思考
// Token 数」时做一次本地兜底估算。样本有上限，超出部分只记字符数，结算时
// 按总字符数与样本字符数的比例外推。
//
// 只累积正文，不做任何改写：它既不影响下发给客户端的内容，也不参与计费，
// 唯一的用途是日志详情里那个带「本地估算」标记的数字。
type ReasoningTextSample struct {
	// sample 只存前 reasoningTextSampleLimit 字节，按 UTF-8 边界截断。
	sample string
	// chars 是全部思考正文的字符数（rune），包含没有被存进样本的部分。
	chars int
}

// Observe 记录一段思考正文。空串直接忽略，保证没有思考的响应不留痕迹。
func (s *ReasoningTextSample) Observe(text string) {
	if s == nil || text == "" {
		return
	}
	s.chars += utf8.RuneCountInString(text)
	if len(s.sample) >= reasoningTextSampleLimit {
		return
	}
	remain := reasoningTextSampleLimit - len(s.sample)
	if len(text) <= remain {
		s.sample += text
		return
	}
	// 截断点必须落在 rune 边界上，否则样本尾部会出现半个汉字，
	// 分词器会把替换字符算进 Token 数。
	cut := remain
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	s.sample += text[:cut]
}

// Reset 清空累积，渠道重试时由 InitChannelMeta 调用，避免把上一次尝试的
// 思考正文算进这一条日志。
func (s *ReasoningTextSample) Reset() {
	if s == nil {
		return
	}
	s.sample = ""
	s.chars = 0
}

// Chars 返回已经观察到的思考正文字符总数。
func (s *ReasoningTextSample) Chars() int {
	if s == nil {
		return 0
	}
	return s.chars
}

// Text 返回保留的思考正文样本，样本为空说明上游全程没给思考正文。
func (s *ReasoningTextSample) Text() string {
	if s == nil {
		return ""
	}
	return s.sample
}
