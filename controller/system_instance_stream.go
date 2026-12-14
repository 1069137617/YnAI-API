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
package controller

import (
	"bytes"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

const (
	systemInstanceStreamWriteTimeout = 10 * time.Second
	// systemInstanceStreamReadTimeout 靠 ping/pong 续期，超时说明连接已经死了。
	systemInstanceStreamReadTimeout  = 90 * time.Second
	systemInstanceStreamPingInterval = 20 * time.Second
	// systemInstanceStreamMaxLifetime 主动断开长连接，避免经过未知代理时留下僵死会话；
	// 前端会自动重连并拿到新快照。
	systemInstanceStreamMaxLifetime = 30 * time.Minute
	// systemInstanceStreamLiveInterval 是实时推送间隔：每秒用本机采样重算一次快照，
	// 心跳落库仍按 10 秒一次，秒级新鲜度由内存采样提供；节点掉线后不再有心跳事件，
	// online→stale 的转换也由这次重算带出去。
	systemInstanceStreamLiveInterval = time.Second
)

type systemInstanceStreamMessage struct {
	Type       string                         `json:"type"`
	Instances  []model.SystemInstanceResponse `json:"instances,omitempty"`
	ServerTime int64                          `json:"server_time,omitempty"`
}

// StreamSystemInstances 通过 WebSocket 推送部署内各节点的状态、心跳与带宽。
//
// 鉴权：浏览器不能在 WebSocket 握手里加 Authorization 头，前端把访问令牌放进
// Sec-WebSocket-Protocol，由 middleware.DashboardWebSocketAuth 搬到请求头后走
// 标准 RootAuth 链路，因此这里不再重复校验身份。
//
// 推送时机：固定每秒一帧，用本机最新采样重算（CPU、内存、磁盘、上下行带宽）。
// 心跳落库经 Redis 广播唤醒其他节点后只标记实例行需要重读，由下一拍合并推送，
// 因此推送节奏不会因为心跳插进来而抖出两帧。实例行只在心跳变化时重读，一条控制台
// 连接不会把数据库打成每秒一查；快照内容没变就不发，保持连接安静。
func StreamSystemInstances(c *gin.Context) {
	upgrader := websocket.Upgrader{
		HandshakeTimeout: 15 * time.Second,
		// 令牌在子协议里，跨站页面拿不到；放开 Origin 检查即可兼容反代换域名的情况。
		CheckOrigin: func(_ *http.Request) bool { return true },
	}
	// 浏览器要求服务端从自己提供的子协议里选一个，原样回显令牌子协议。
	for _, protocol := range websocket.Subprotocols(c.Request) {
		if strings.HasPrefix(protocol, middleware.DashboardWebSocketTokenProtocolPrefix) {
			upgrader.Subprotocols = []string{protocol}
			break
		}
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		logger.LogWarn(c, common.LogText("failed to upgrade system instance websocket: %s", err.Error()))
		return
	}
	defer func() {
		_ = conn.Close()
	}()

	changes, unsubscribe := service.SubscribeSystemInstanceChanges()
	defer unsubscribe()

	// 实例行在连接内缓存，只在心跳变化时重读；每秒的推送用本机采样覆盖本节点，
	// 于是数据库读次数与心跳频率一致（10 秒一次），与推送频率无关。
	var instances []*model.SystemInstance
	loadInstances := func() bool {
		loaded, err := model.ListSystemInstances()
		if err != nil {
			logger.LogWarn(c, common.LogText("failed to read system instance rows: %s", err.Error()))
			return false
		}
		instances = loaded
		return true
	}
	// 重读失败时保留上次的行并在下一拍重试。
	dirty := !loadInstances()

	var lastPayload []byte
	// push 用缓存的心跳行重算快照，内容有变化才写给客户端；返回 false 表示连接已不可用。
	push := func() bool {
		responses := service.LiveSystemInstanceResponses(instances, common.GetTimestamp())
		payload, err := common.Marshal(responses)
		if err != nil {
			return true
		}
		if bytes.Equal(payload, lastPayload) {
			return true
		}
		lastPayload = payload
		_ = conn.SetWriteDeadline(time.Now().Add(systemInstanceStreamWriteTimeout))
		message := systemInstanceStreamMessage{
			Type:       "snapshot",
			Instances:  responses,
			ServerTime: common.GetTimestamp(),
		}
		return conn.WriteJSON(message) == nil
	}

	if !push() {
		return
	}

	// 必须有读循环，gorilla 才会处理 pong 并感知对端关闭。
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		conn.SetReadLimit(4096)
		_ = conn.SetReadDeadline(time.Now().Add(systemInstanceStreamReadTimeout))
		conn.SetPongHandler(func(string) error {
			return conn.SetReadDeadline(time.Now().Add(systemInstanceStreamReadTimeout))
		})
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	pingTicker := time.NewTicker(systemInstanceStreamPingInterval)
	defer pingTicker.Stop()
	liveTicker := time.NewTicker(systemInstanceStreamLiveInterval)
	defer liveTicker.Stop()
	lifetime := time.NewTimer(systemInstanceStreamMaxLifetime)
	defer lifetime.Stop()

	for {
		select {
		case <-closed:
			return
		case <-lifetime.C:
			_ = conn.WriteControl(
				websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseNormalClosure, "stream lifetime reached"),
				time.Now().Add(systemInstanceStreamWriteTimeout),
			)
			return
		case <-changes:
			// 心跳变化只标记需要重读，由下一拍统一推送，避免同一秒发出两帧。
			dirty = true
		case <-liveTicker.C:
			if dirty && loadInstances() {
				dirty = false
			}
			if !push() {
				return
			}
		case <-pingTicker.C:
			if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(systemInstanceStreamWriteTimeout)); err != nil {
				return
			}
		}
	}
}
