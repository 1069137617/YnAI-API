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

	// ChannelAnomalySampleBytes 逐条样本正文保留的最大字节数。MySQL 的 TEXT 列
	// 上限 65535 字节，这里留出余量；流式累积缓冲也用同一个上限。
	ChannelAnomalySampleBytes = 60000

	// channelAnomalyLatestSampleLimit 聚合表「最近一次」样本列的上限：只够看出
	// 上游吐了什么，供请求策略页弹窗展示。每一次的完整样本走 ChannelAnomalySample。
	channelAnomalyLatestSampleLimit = 2000
)

type channelAnomalyEventType int

const (
	// channelAnomalyEventIncrease 判定命中：聚合计数 +1，并把当前样本写成最近样本。
	channelAnomalyEventIncrease channelAnomalyEventType = iota
	// channelAnomalyEventUpdateLatest 只覆盖聚合表的最近样本，不累加计数。
	channelAnomalyEventUpdateLatest
	// channelAnomalyEventFinish 收尾补全：更新聚合表最近样本，并追加一条逐条样本。
	channelAnomalyEventFinish
)

type channelAnomalyEvent struct {
	eventType channelAnomalyEventType
	channelId int
	kind      string
	sample    string
	requestId string
	userId    int
	modelName string
}

var (
	channelAnomalyOnce  sync.Once
	channelAnomalyQueue chan channelAnomalyEvent
)

// handleChannelAnomalyEvent 落库一条异常事件。队列是单协程顺序消费的，所以
// 「先记计数、后覆盖样本」两个事件入队顺序即落库顺序。
func handleChannelAnomalyEvent(event channelAnomalyEvent) error {
	now := common.GetTimestamp()
	switch event.eventType {
	case channelAnomalyEventUpdateLatest:
		return model.UpdateChannelAnomalySample(event.channelId, event.kind, truncateChannelAnomalySample(event.sample), now)
	case channelAnomalyEventFinish:
		if err := model.UpdateChannelAnomalySample(event.channelId, event.kind, truncateChannelAnomalySample(event.sample), now); err != nil {
			return err
		}
		return model.InsertChannelAnomalySample(&model.ChannelAnomalySample{
			ChannelId:  event.channelId,
			Kind:       event.kind,
			RequestId:  event.requestId,
			UserId:     event.userId,
			ModelName:  event.modelName,
			SampleBody: truncateChannelAnomalyFullSample(event.sample),
			CreatedAt:  now,
		})
	default:
		return model.IncreaseChannelAnomaly(event.channelId, event.kind, truncateChannelAnomalySample(event.sample), now)
	}
}

// startChannelAnomalyWorker 起唯一的消费协程。
func startChannelAnomalyWorker() {
	channelAnomalyQueue = make(chan channelAnomalyEvent, 1024)
	go func() {
		for event := range channelAnomalyQueue {
			if err := handleChannelAnomalyEvent(event); err != nil {
				common.SysLog(common.LogText("record channel anomaly failed: %s", err.Error()))
			}
		}
	}()
}

// RecordChannelAnomaly 异步累计一次渠道响应异常，并保留当前样本到聚合表的
// 最近样本列（sample 为空表示这次没采到正文）。统计失败、队列积压都不影响
// 中继路径：队列满时直接丢弃，宁可少记一次也不拖慢响应。
func RecordChannelAnomaly(channelId int, kind string, sample string) {
	enqueueChannelAnomaly(channelAnomalyEvent{
		eventType: channelAnomalyEventIncrease,
		channelId: channelId,
		kind:      kind,
		sample:    sample,
	})
}

// UpdateChannelAnomalySample 用更完整的正文样本覆盖当天已记录行的最近样本，
// 不累加计数。与 RecordChannelAnomaly 共用同一个队列，保证插入在前、覆盖在后。
func UpdateChannelAnomalySample(channelId int, kind string, sample string) {
	enqueueChannelAnomaly(channelAnomalyEvent{
		eventType: channelAnomalyEventUpdateLatest,
		channelId: channelId,
		kind:      kind,
		sample:    sample,
	})
}

// FinishChannelAnomalySample 在响应收尾时补全样本：把聚合表的最近样本覆盖成
// 完整正文（≤2000 字节），并在逐条样本表追加一行（≤ChannelAnomalySampleBytes）。
// 流式在判定时先 RecordChannelAnomaly 记计数，收尾再调用本函数；非流式一次拿全
// 正文，直接连续调用这两个函数即可。requestId/userId/modelName 用于和 logs 关联。
func FinishChannelAnomalySample(channelId int, kind string, sample string, requestId string, userId int, modelName string) {
	enqueueChannelAnomaly(channelAnomalyEvent{
		eventType: channelAnomalyEventFinish,
		channelId: channelId,
		kind:      kind,
		sample:    sample,
		requestId: requestId,
		userId:    userId,
		modelName: modelName,
	})
}

func enqueueChannelAnomaly(event channelAnomalyEvent) {
	if event.channelId <= 0 || event.kind == "" {
		return
	}
	// 数据库还没就绪（启动早期、单元测试）时直接跳过，避免工作协程空指针。
	if model.DB == nil {
		return
	}
	if event.eventType == channelAnomalyEventFinish {
		event.sample = truncateChannelAnomalyFullSample(event.sample)
	} else {
		event.sample = truncateChannelAnomalySample(event.sample)
	}
	channelAnomalyOnce.Do(startChannelAnomalyWorker)
	select {
	case channelAnomalyQueue <- event:
	default:
	}
}

// truncateChannelAnomalySample 按聚合表最近样本列的上限截断。
func truncateChannelAnomalySample(sample string) string {
	return truncateChannelAnomalyText(sample, channelAnomalyLatestSampleLimit)
}

// truncateChannelAnomalyFullSample 按逐条样本上限截断（与流式累积缓冲共用）。
func truncateChannelAnomalyFullSample(sample string) string {
	return truncateChannelAnomalyText(sample, ChannelAnomalySampleBytes)
}

// truncateChannelAnomalyText 按字节上限截断样本正文，并回退到 UTF-8 字符边界，
// 避免把一个汉字切成半个字节导致入库或显示乱码。
func truncateChannelAnomalyText(sample string, limit int) string {
	if limit <= 0 || len(sample) <= limit {
		return sample
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(sample[cut]) {
		cut--
	}
	return sample[:cut] + "…"
}
