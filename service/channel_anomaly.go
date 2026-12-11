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

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

// 响应异常类型。新增判据时在这里登记，统计表按 kind 分桶。
const (
	// ChannelAnomalyThinkingLeak 表示上游把思考写进了正文。
	ChannelAnomalyThinkingLeak = "thinking_leak"
)

type channelAnomalyEvent struct {
	channelId int
	kind      string
}

var (
	channelAnomalyOnce  sync.Once
	channelAnomalyQueue chan channelAnomalyEvent
)

// RecordChannelAnomaly 异步累计一次渠道响应异常。统计失败、队列积压都不影响
// 中继路径：队列满时直接丢弃，宁可少记一次也不拖慢响应。
func RecordChannelAnomaly(channelId int, kind string) {
	if channelId <= 0 || kind == "" {
		return
	}
	// 数据库还没就绪（启动早期、单元测试）时直接跳过，避免工作协程空指针。
	if model.DB == nil {
		return
	}
	channelAnomalyOnce.Do(func() {
		channelAnomalyQueue = make(chan channelAnomalyEvent, 1024)
		go func() {
			for event := range channelAnomalyQueue {
				if err := model.IncreaseChannelAnomaly(event.channelId, event.kind, common.GetTimestamp()); err != nil {
					common.SysLog(common.LogText("record channel anomaly failed: %s", err.Error()))
				}
			}
		}()
	})
	select {
	case channelAnomalyQueue <- channelAnomalyEvent{channelId: channelId, kind: kind}:
	default:
	}
}
