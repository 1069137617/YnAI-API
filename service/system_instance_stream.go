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
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const (
	// systemInstanceStreamTopicPrefix 是跨节点唤醒推送的 Redis 频道前缀；频道名带上
	// 数据库序号，避免共用同一个 Redis 的独立部署互相唤醒。
	systemInstanceStreamTopicPrefix = "new-api:system-instance:changed"
	// systemInstanceStreamBuffer 只留一个待消费信号：心跳密集时订阅者不必堆积重复通知。
	systemInstanceStreamBuffer = 1
)

type systemInstanceChangeEvent struct {
	Origin string `json:"origin"`
}

// systemInstanceStreamHub 把"实例快照可能已变化"的信号广播给本节点的推送连接。
// 信号只负责唤醒，订阅者收到后自己重读快照，因此不携带数据、也不会堆积。
type systemInstanceStreamHub struct {
	mu     sync.Mutex
	nextID int
	subs   map[int]chan struct{}

	originOnce sync.Once
	origin     string
	subOnce    sync.Once
}

var instanceStreamHub = &systemInstanceStreamHub{subs: map[int]chan struct{}{}}

// SubscribeSystemInstanceChanges 订阅实例变化信号，cancel 必须调用。
func SubscribeSystemInstanceChanges() (<-chan struct{}, func()) {
	hub := instanceStreamHub
	hub.mu.Lock()
	id := hub.nextID
	hub.nextID++
	ch := make(chan struct{}, systemInstanceStreamBuffer)
	hub.subs[id] = ch
	hub.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			hub.mu.Lock()
			delete(hub.subs, id)
			hub.mu.Unlock()
		})
	}
	return ch, cancel
}

// NotifySystemInstanceChanged 告诉本节点与其他节点的订阅者重读实例快照。
func NotifySystemInstanceChanged() {
	instanceStreamHub.wake()
	if !common.RedisEnabled || common.RDB == nil {
		return
	}
	payload, err := common.Marshal(systemInstanceChangeEvent{Origin: instanceStreamHub.originID()})
	if err != nil {
		return
	}
	topic := fmt.Sprintf("%s:db:%d", systemInstanceStreamTopicPrefix, common.RDB.Options().DB)
	if err := common.RDB.Publish(context.Background(), topic, payload).Err(); err != nil {
		common.SysLog(common.LogText("failed to publish system instance change: %v", err))
	}
}

// StartSystemInstanceStreamSubscriber 监听其他节点的心跳广播；没有 Redis 时退化为
// 单节点推送，控制台仍会收到本节点心跳触发的更新。
func StartSystemInstanceStreamSubscriber(ctx context.Context) {
	rdb := common.RDB
	if !common.RedisEnabled || rdb == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	hub := instanceStreamHub
	hub.subOnce.Do(func() {
		go func() {
			topic := fmt.Sprintf("%s:db:%d", systemInstanceStreamTopicPrefix, rdb.Options().DB)
			pubsub := rdb.Subscribe(ctx, topic)
			defer pubsub.Close()
			origin := hub.originID()
			for {
				select {
				case <-ctx.Done():
					return
				case message, ok := <-pubsub.Channel():
					if !ok {
						return
					}
					var event systemInstanceChangeEvent
					if err := common.Unmarshal([]byte(message.Payload), &event); err != nil {
						common.SysLog(common.LogText("failed to unmarshal system instance change event: %v", err))
						continue
					}
					// 本节点发出的通知已在 NotifySystemInstanceChanged 里唤醒过一次。
					if event.Origin == origin {
						continue
					}
					hub.wake()
				}
			}
		}()
	})
}

// SystemInstanceSnapshot 读一次实例表并换算成带状态与实时采样的响应；REST 与推送共用。
func SystemInstanceSnapshot() ([]model.SystemInstanceResponse, error) {
	instances, err := model.ListSystemInstances()
	if err != nil {
		return nil, err
	}
	return LiveSystemInstanceResponses(instances, common.GetTimestamp()), nil
}

// LiveSystemInstanceResponses 把心跳行换算成响应，并用本进程此刻的采样覆盖本节点这一行。
// 只有本节点能拿到秒级新值：其他节点的最新采样必须靠它们各自的心跳跨进程带过来。
func LiveSystemInstanceResponses(instances []*model.SystemInstance, now int64) []model.SystemInstanceResponse {
	responses := make([]model.SystemInstanceResponse, 0, len(instances))
	for _, instance := range instances {
		responses = append(responses, instance.ToResponse(now))
	}
	info, err := BuildCurrentSystemInstanceInfo()
	if err != nil {
		return responses
	}
	for i := range responses {
		if responses[i].NodeName != info.Node.Name {
			continue
		}
		// 本进程正在服务这条连接，活着是既定事实；状态与心跳时间一并用当前值，
		// 免得面板显示「资源每秒在变、最近心跳却停在 10 秒前」。
		responses[i].Info = info
		responses[i].LastSeenAt = now
		responses[i].Status = model.SystemInstanceStatusOnline
		break
	}
	return responses
}

func (hub *systemInstanceStreamHub) wake() {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	for _, ch := range hub.subs {
		select {
		case ch <- struct{}{}:
		default:
			// 已有待消费信号，重复唤醒没有意义。
		}
	}
}

func (hub *systemInstanceStreamHub) originID() string {
	hub.originOnce.Do(func() {
		name := common.NodeName
		if name == "" {
			name = "node"
		}
		hub.origin = fmt.Sprintf("%s-%d-%d", name, os.Getpid(), time.Now().UnixNano())
	})
	return hub.origin
}
