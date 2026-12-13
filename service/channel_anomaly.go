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
	"sync"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

// 响应异常类型。新增判据时在这里登记，统计表按 kind 分桶。
const (
	// ChannelAnomalyThinkingLeak 表示上游把思考写进了正文。
	ChannelAnomalyThinkingLeak = "thinking_leak"
)

// channelAnomalySampleLimit 单条样本正文保留的最大字节数：够看出上游吐了什么，
// 又不至于把几 MB 的响应整段写进统计表。
const channelAnomalySampleLimit = 2000

type channelAnomalyEvent struct {
	channelId int
	kind      string
	sample    string
	// sampleOnly 表示只覆盖样本不累加计数：流式响应收尾补样本时用。
	sampleOnly bool
}

var (
	channelAnomalyOnce  sync.Once
	channelAnomalyQueue chan channelAnomalyEvent
)

// startChannelAnomalyWorker 起唯一的消费协程。队列是单协程顺序消费的，
// 所以「先记计数、后覆盖样本」两个事件入队顺序即落库顺序。
func startChannelAnomalyWorker() {
	channelAnomalyQueue = make(chan channelAnomalyEvent, 1024)
	go func() {
		for event := range channelAnomalyQueue {
			var err error
			if event.sampleOnly {
				err = model.UpdateChannelAnomalySample(event.channelId, event.kind, event.sample, common.GetTimestamp())
			} else {
				err = model.IncreaseChannelAnomaly(event.channelId, event.kind, event.sample, common.GetTimestamp())
			}
			if err != nil {
				common.SysLog(common.LogText("record channel anomaly failed: %s", err.Error()))
			}
		}
	}()
}

// RecordChannelAnomaly 异步累计一次渠道响应异常，并保留这次响应的正文片段
// （sample 为空表示这次没采到正文）。统计失败、队列积压都不影响中继路径：
// 队列满时直接丢弃，宁可少记一次也不拖慢响应。
func RecordChannelAnomaly(channelId int, kind string, sample string) {
	enqueueChannelAnomaly(channelId, kind, sample, false)
}

// UpdateChannelAnomalySample 用更完整的正文样本覆盖当天已记录的行，不累加计数。
// 与 RecordChannelAnomaly 共用同一个队列，保证插入在前、覆盖在后。
func UpdateChannelAnomalySample(channelId int, kind string, sample string) {
	enqueueChannelAnomaly(channelId, kind, sample, true)
}

func enqueueChannelAnomaly(channelId int, kind string, sample string, sampleOnly bool) {
	if channelId <= 0 || kind == "" {
		return
	}
	// 数据库还没就绪（启动早期、单元测试）时直接跳过，避免工作协程空指针。
	if model.DB == nil {
		return
	}
	sample = truncateChannelAnomalySample(sample)
	channelAnomalyOnce.Do(startChannelAnomalyWorker)
	select {
	case channelAnomalyQueue <- channelAnomalyEvent{channelId: channelId, kind: kind, sample: sample, sampleOnly: sampleOnly}:
	default:
	}
}

// truncateChannelAnomalySample 按字节上限截断样本正文，并回退到 UTF-8 字符边界，
// 避免把一个汉字切成半个字节导致入库或显示乱码。
func truncateChannelAnomalySample(sample string) string {
	if len(sample) <= channelAnomalySampleLimit {
		return sample
	}
	cut := channelAnomalySampleLimit
	for cut > 0 && !utf8.RuneStart(sample[cut]) {
		cut--
	}
	return sample[:cut] + "…"
}
