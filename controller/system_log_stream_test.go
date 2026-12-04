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
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStreamSystemLogsWebSocketDeliversLiveLines(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET("/api/system-info/logs/ws", middleware.DashboardWebSocketAuth(), StreamSystemLogs)
	server := httptest.NewServer(engine)
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/system-info/logs/ws"
	dialer := websocket.Dialer{
		Subprotocols: []string{middleware.DashboardWebSocketTokenProtocolPrefix + "header.payload.signature"},
	}
	conn, _, err := dialer.Dial(wsURL, nil)
	require.NoError(t, err)
	defer func() {
		_ = conn.Close()
	}()

	// 令牌子协议要被服务端原样回显，否则浏览器会认为协商失败。
	assert.Equal(t, middleware.DashboardWebSocketTokenProtocolPrefix+"header.payload.signature", conn.Subprotocol())

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	var meta systemLogStreamMessage
	require.NoError(t, conn.ReadJSON(&meta))
	assert.Equal(t, "meta", meta.Type)

	// 通过日志流的 tee writer 写一行，模拟真实的 logger 输出。
	streamOut, _ := logger.StreamWriters()
	_, err = fmt.Fprintf(streamOut, "[INFO] %s | SYSTEM | websocket live line\n", time.Now().Format("2006/01/02 - 15:04:05"))
	require.NoError(t, err)

	line := readStreamLine(t, conn, "websocket live line")
	assert.Equal(t, "INFO", line.Level)
	assert.Empty(t, line.RequestID)
}

func TestGetRecentSystemLogsUsesCursor(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET("/api/system-info/logs/recent", GetRecentSystemLogs)

	cursor := logger.StreamLatestSeq()
	streamOut, _ := logger.StreamWriters()
	_, err := fmt.Fprintf(streamOut, "[WARN] %s | SYSTEM | polling fallback line\n", time.Now().Format("2006/01/02 - 15:04:05"))
	require.NoError(t, err)

	request := httptest.NewRequest("GET", fmt.Sprintf("/api/system-info/logs/recent?after_seq=%d", cursor), nil)
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	require.Equal(t, 200, recorder.Code)

	var response struct {
		Success bool `json:"success"`
		Data    struct {
			Node      string              `json:"node"`
			Version   string              `json:"version"`
			Lines     []logger.StreamLine `json:"lines"`
			LatestSeq int64               `json:"latest_seq"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Success)
	require.NotEmpty(t, response.Data.Lines)
	assert.Equal(t, "polling fallback line", response.Data.Lines[len(response.Data.Lines)-1].Message)
	assert.Greater(t, response.Data.LatestSeq, cursor)
}

func readStreamLine(t *testing.T, conn *websocket.Conn, wantMessage string) logger.StreamLine {
	t.Helper()
	for i := 0; i < 50; i++ {
		require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
		var message systemLogStreamMessage
		require.NoError(t, conn.ReadJSON(&message))
		if message.Type == "log" && message.Line != nil && message.Line.Message == wantMessage {
			return *message.Line
		}
	}
	t.Fatalf("did not receive log line %q", wantMessage)
	return logger.StreamLine{}
}
