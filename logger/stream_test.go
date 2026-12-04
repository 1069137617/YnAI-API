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
package logger

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseStreamLine(t *testing.T) {
	tests := []struct {
		name      string
		raw       string
		wantLevel string
		wantTS    string
		wantMsg   string
		wantReqID string
		wantTag   string
		wantStat  int
		wantLat   string
		wantIP    string
	}{
		{
			name:      "application log with system request id",
			raw:       "[INFO] 2026/11/13 - 12:00:00 | SYSTEM | channel affinity refreshed ",
			wantLevel: "INFO",
			wantTS:    "2026/11/13 - 12:00:00",
			wantMsg:   "channel affinity refreshed",
		},
		{
			name:      "application log keeps embedded separators",
			raw:       "[WARN] 2026/11/13 - 12:00:01 | req-123 | upstream slow | retrying",
			wantLevel: "WARN",
			wantTS:    "2026/11/13 - 12:00:01",
			wantReqID: "req-123",
			wantMsg:   "upstream slow | retrying",
		},
		{
			name:      "gin access log",
			raw:       "[GIN] 2026/11/13 - 12:00:02 | web | 8f3c | 200 |      1.23ms |      10.0.0.9 | GET /api/system-info/logs/ws",
			wantLevel: "GIN",
			wantTS:    "2026/11/13 - 12:00:02",
			wantMsg:   "GET /api/system-info/logs/ws",
			wantReqID: "8f3c",
			wantStat:  200,
			wantLat:   "1.23ms",
			wantIP:    "10.0.0.9",
		},
		{
			name:      "gin access log with route tag",
			raw:       "[GIN] 2026/11/13 - 12:00:03 | relay | 8f3d | 502 |    730.00ms |  2001:db8::1 | POST /v1/chat/completions",
			wantLevel: "GIN",
			wantTS:    "2026/11/13 - 12:00:03",
			wantTag:   "relay",
			wantMsg:   "POST /v1/chat/completions",
			wantReqID: "8f3d",
			wantStat:  502,
			wantLat:   "730.00ms",
			wantIP:    "2001:db8::1",
		},
		{
			name:      "system log keeps whole message",
			raw:       "[SYS] 2026/11/13 - 12:00:04 | closed 1 active websocket connection(s)",
			wantLevel: "SYS",
			wantTS:    "2026/11/13 - 12:00:04",
			wantMsg:   "closed 1 active websocket connection(s)",
		},
		{
			name:      "fatal log",
			raw:       "[FATAL] 2026/11/13 - 12:00:05 | failed to open log file ",
			wantLevel: "FATAL",
			wantTS:    "2026/11/13 - 12:00:05",
			wantMsg:   "failed to open log file",
		},
		{
			name:      "gin debug registration line has no timestamp",
			raw:       "[GIN-debug] GET /api/system-info/logs/ws --> handler (5 handlers)",
			wantLevel: "GIN",
			wantMsg:   "GET /api/system-info/logs/ws --> handler (5 handlers)",
		},
		{
			name:      "panic stack line keeps raw text",
			raw:       "\tpanic: runtime error: invalid memory address",
			wantLevel: "LOG",
			wantMsg:   "\tpanic: runtime error: invalid memory address",
		},
		{
			name:      "ansi colors are stripped",
			raw:       "  \x1b[32mNew API v1.0.16 ready in 12 ms\x1b[0m",
			wantLevel: "LOG",
			wantMsg:   "  New API v1.0.16 ready in 12 ms",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			line := parseStreamLine(tt.raw)
			assert.Equal(t, tt.wantLevel, line.Level)
			assert.Equal(t, tt.wantTS, line.TS)
			assert.Equal(t, tt.wantMsg, line.Message)
			assert.Equal(t, tt.wantReqID, line.RequestID)
			assert.Equal(t, tt.wantTag, line.Tag)
			assert.Equal(t, tt.wantStat, line.Status)
			assert.Equal(t, tt.wantLat, line.Latency)
			assert.Equal(t, tt.wantIP, line.ClientIP)
		})
	}
}

func TestStreamLineWriterSplitsChunks(t *testing.T) {
	writer := &streamLineWriter{}
	subscription := SubscribeStream()
	defer subscription.Close()

	// 模拟彩色启动横幅那种分片写入：一行被拆成三次 Write。
	_, err := writer.Write([]byte("[INFO] 2026/11/13 - 12:00:00 | SYSTEM | half"))
	require.NoError(t, err)
	_, err = writer.Write([]byte(" line\n[WARN] 2026/11/13 - 12:00:01 | SYSTEM | second"))
	require.NoError(t, err)
	_, err = writer.Write([]byte(" line\n"))
	require.NoError(t, err)

	first := receiveStreamLine(t, subscription)
	second := receiveStreamLine(t, subscription)
	assert.Equal(t, "INFO", first.Level)
	assert.Equal(t, "half line", first.Message)
	assert.Equal(t, "WARN", second.Level)
	assert.Equal(t, "second line", second.Message)
}

func TestStreamLineWriterTruncatesLongLines(t *testing.T) {
	writer := &streamLineWriter{}
	subscription := SubscribeStream()
	defer subscription.Close()

	message := strings.Repeat("x", streamMaxLineBytes+100)
	_, err := writer.Write([]byte("[INFO] 2026/11/13 - 12:00:00 | SYSTEM | " + message + "\n"))
	require.NoError(t, err)

	line := receiveStreamLine(t, subscription)
	assert.LessOrEqual(t, len(line.Message), streamMaxLineBytes+len(" …"))
	assert.True(t, strings.HasSuffix(line.Message, "…"))
}

func TestStreamSnapshotOrderAndCursor(t *testing.T) {
	hub := &streamHub{buf: make([]StreamLine, 0, streamBufferLines), subs: make(map[*StreamSubscription]struct{})}
	for i := 0; i < 5; i++ {
		hub.publish(StreamLine{Level: "INFO", Message: "line"})
	}

	snapshot := hub.snapshot(3)
	require.Len(t, snapshot, 3)
	assert.Equal(t, int64(3), snapshot[0].Seq)
	assert.Equal(t, int64(5), snapshot[2].Seq)

	after := hub.linesAfter(2, 0)
	require.Len(t, after, 3)
	assert.Equal(t, int64(3), after[0].Seq)
	assert.Equal(t, int64(5), hub.latestSeq())
}

func TestStreamHubDropsWhenSubscriberIsSlow(t *testing.T) {
	hub := &streamHub{buf: make([]StreamLine, 0, streamBufferLines), subs: make(map[*StreamSubscription]struct{})}
	sub := hub.subscribe()
	defer sub.Close()

	for i := 0; i < streamSubscriberBuffer+10; i++ {
		hub.publish(StreamLine{Level: "INFO", Message: "flood"})
	}
	assert.Equal(t, int64(10), sub.TakeDropped())
	assert.Equal(t, int64(0), sub.TakeDropped())
}

func receiveStreamLine(t *testing.T, subscription *StreamSubscription) StreamLine {
	t.Helper()
	select {
	case line := <-subscription.C():
		return line
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for stream line")
		return StreamLine{}
	}
}
