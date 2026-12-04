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
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

const (
	// systemLogReplayLines 是新连接建立时回放的历史行数，让面板一打开就有上下文。
	systemLogReplayLines  = 300
	systemLogWriteTimeout = 10 * time.Second
	// systemLogReadTimeout 靠 ping/pong 续期，超时说明连接已经死了。
	systemLogReadTimeout  = 90 * time.Second
	systemLogPingInterval = 20 * time.Second
	// systemLogMaxLifetime 主动断开长连接，避免经过未知代理时留下僵死会话；
	// 前端会自动重连并从服务端的历史缓冲续上。
	systemLogMaxLifetime = 30 * time.Minute
)

type systemLogStreamMessage struct {
	Type       string             `json:"type"`
	Node       string             `json:"node,omitempty"`
	Version    string             `json:"version,omitempty"`
	Buffered   int                `json:"buffered,omitempty"`
	Line       *logger.StreamLine `json:"line,omitempty"`
	Count      int64              `json:"count,omitempty"`
	ServerTime int64              `json:"server_time,omitempty"`
}

// StreamSystemLogs 通过 WebSocket 推送当前节点的服务端日志。
//
// 鉴权：浏览器不能在 WebSocket 握手里加 Authorization 头，前端把访问令牌放进
// Sec-WebSocket-Protocol，由 middleware.DashboardWebSocketAuth 搬到请求头后走
// 标准 RootAuth 链路，因此这里不再重复校验身份。
func StreamSystemLogs(c *gin.Context) {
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
		logger.LogWarn(c, common.LogText("failed to upgrade system log websocket: %s", err.Error()))
		return
	}
	defer func() {
		_ = conn.Close()
	}()

	subscription := logger.SubscribeStream()
	defer subscription.Close()

	writeMessage := func(message systemLogStreamMessage) error {
		_ = conn.SetWriteDeadline(time.Now().Add(systemLogWriteTimeout))
		return conn.WriteJSON(message)
	}

	history := logger.StreamSnapshot(systemLogReplayLines)
	if err := writeMessage(systemLogStreamMessage{
		Type:     "meta",
		Node:     common.NodeName,
		Version:  common.Version,
		Buffered: len(history),
	}); err != nil {
		return
	}
	for i := range history {
		line := history[i]
		if err := writeMessage(systemLogStreamMessage{Type: "log", Line: &line}); err != nil {
			return
		}
	}

	// 必须有读循环，gorilla 才会处理 pong 并感知对端关闭。
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		conn.SetReadLimit(4096)
		_ = conn.SetReadDeadline(time.Now().Add(systemLogReadTimeout))
		conn.SetPongHandler(func(string) error {
			return conn.SetReadDeadline(time.Now().Add(systemLogReadTimeout))
		})
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	pingTicker := time.NewTicker(systemLogPingInterval)
	defer pingTicker.Stop()
	lifetime := time.NewTimer(systemLogMaxLifetime)
	defer lifetime.Stop()

	for {
		select {
		case <-closed:
			return
		case <-lifetime.C:
			_ = conn.WriteControl(
				websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseNormalClosure, "stream lifetime reached"),
				time.Now().Add(systemLogWriteTimeout),
			)
			return
		case <-pingTicker.C:
			if dropped := subscription.TakeDropped(); dropped > 0 {
				if err := writeMessage(systemLogStreamMessage{Type: "dropped", Count: dropped}); err != nil {
					return
				}
			}
			if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(systemLogWriteTimeout)); err != nil {
				return
			}
		case line, ok := <-subscription.C():
			if !ok {
				return
			}
			if err := writeMessage(systemLogStreamMessage{Type: "log", Line: &line}); err != nil {
				return
			}
		}
	}
}

// GetRecentSystemLogs 是 WebSocket 不可用时的轮询兜底：按游标增量拉取日志行。
func GetRecentSystemLogs(c *gin.Context) {
	afterSeq, _ := strconv.ParseInt(c.Query("after_seq"), 10, 64)
	limit := 300
	if raw := c.Query("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			limit = min(parsed, 800)
		}
	}

	lines := logger.StreamLinesAfter(afterSeq, limit)
	latestSeq := logger.StreamLatestSeq()
	if latestSeq == 0 {
		latestSeq = afterSeq
	}
	common.ApiSuccess(c, gin.H{
		"node":       common.NodeName,
		"version":    common.Version,
		"lines":      lines,
		"latest_seq": latestSeq,
	})
}
