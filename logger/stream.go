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
	"bytes"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
)

// 实时日志流：把写进服务端日志的每一行（应用日志、[GIN] 访问日志、[SYS] 系统日志、
// panic 堆栈）旁路一份给后台页面的 WebSocket。
//
// 实现方式是给 gin.DefaultWriter/DefaultErrorWriter 套一层 tee writer，因此不需要在
// 每个 logger.LogXxx 调用点埋点，日志文件里有什么，面板里就能看到什么。

const (
	// streamBufferLines 是断线/新连接时回放的历史行数上限。
	streamBufferLines = 800
	// streamSubscriberBuffer 是每个订阅者的待发队列长度；写满说明消费端跟不上，
	// 直接丢弃并计数，绝不阻塞写日志的请求路径。
	streamSubscriberBuffer = 512
	// streamMaxLineBytes 是单行摘要上限，超长行（例如整段请求体）只保留开头，
	// 避免一条日志把浏览器 UI 卡住；日志文件里仍是完整内容。
	streamMaxLineBytes = 4096
	// streamMaxPartialBytes 防止二进制/无换行输出的半行缓冲区无限增长。
	streamMaxPartialBytes = 64 << 10
)

// StreamLine 是推给前端的一行日志。Level 决定前端配色。
type StreamLine struct {
	Seq       int64  `json:"seq"`
	TS        string `json:"ts,omitempty"`
	Level     string `json:"level"`
	Message   string `json:"message"`
	Status    int    `json:"status,omitempty"`
	Latency   string `json:"latency,omitempty"`
	ClientIP  string `json:"ip,omitempty"`
	RequestID string `json:"request_id,omitempty"`
	Tag       string `json:"tag,omitempty"`
}

// StreamSubscription 是一个 WebSocket 连接的订阅句柄。
type StreamSubscription struct {
	ch      chan StreamLine
	dropped atomic.Int64
	hub     *streamHub
}

// C 返回日志行通道。通道只会被写入而不会被关闭，连接结束时由调用方退出循环。
func (s *StreamSubscription) C() <-chan StreamLine {
	return s.ch
}

// TakeDropped 取走并清零“因消费过慢被丢弃”的行数。
func (s *StreamSubscription) TakeDropped() int64 {
	return s.dropped.Swap(0)
}

// Close 注销订阅。
func (s *StreamSubscription) Close() {
	s.hub.unsubscribe(s)
}

type streamHub struct {
	mu    sync.Mutex
	buf   []StreamLine
	start int
	count int
	seq   int64
	subs  map[*StreamSubscription]struct{}
}

var logStreamHub = &streamHub{
	buf:  make([]StreamLine, 0, streamBufferLines),
	subs: make(map[*StreamSubscription]struct{}),
}

func (h *streamHub) publish(line StreamLine) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.seq++
	line.Seq = h.seq
	if h.count < streamBufferLines {
		h.buf = append(h.buf, line)
		h.count++
	} else {
		h.buf[h.start] = line
		h.start = (h.start + 1) % streamBufferLines
	}

	for sub := range h.subs {
		select {
		case sub.ch <- line:
		default:
			sub.dropped.Add(1)
		}
	}
}

func (h *streamHub) subscribe() *StreamSubscription {
	sub := &StreamSubscription{
		ch:  make(chan StreamLine, streamSubscriberBuffer),
		hub: h,
	}
	h.mu.Lock()
	h.subs[sub] = struct{}{}
	h.mu.Unlock()
	return sub
}

func (h *streamHub) unsubscribe(sub *StreamSubscription) {
	h.mu.Lock()
	delete(h.subs, sub)
	h.mu.Unlock()
}

// snapshot 返回最近的历史行（按时间正序）。
func (h *streamHub) snapshot(limit int) []StreamLine {
	h.mu.Lock()
	defer h.mu.Unlock()

	n := h.count
	if limit > 0 && n > limit {
		n = limit
	}
	lines := make([]StreamLine, 0, n)
	for i := h.count - n; i < h.count; i++ {
		lines = append(lines, h.buf[(h.start+i)%streamBufferLines])
	}
	return lines
}

// latestSeq 返回当前最新序号，作为轮询兜底的游标。
func (h *streamHub) latestSeq() int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.seq
}

// linesAfter 返回序号大于 after 的行；after 为 0 时返回最近的 limit 行。
func (h *streamHub) linesAfter(after int64, limit int) []StreamLine {
	all := h.snapshot(0)
	lines := make([]StreamLine, 0, len(all))
	for _, line := range all {
		if after > 0 && line.Seq <= after {
			continue
		}
		lines = append(lines, line)
	}
	if limit > 0 && len(lines) > limit {
		lines = lines[len(lines)-limit:]
	}
	return lines
}

// SubscribeStream 订阅实时日志。
func SubscribeStream() *StreamSubscription {
	return logStreamHub.subscribe()
}

// StreamSnapshot 返回最近的实时日志历史行。
func StreamSnapshot(limit int) []StreamLine {
	return logStreamHub.snapshot(limit)
}

// StreamLinesAfter 返回游标之后的日志行，用于 WebSocket 不可用时的轮询兜底。
func StreamLinesAfter(after int64, limit int) []StreamLine {
	return logStreamHub.linesAfter(after, limit)
}

// StreamLatestSeq 返回实时日志的最新序号。
func StreamLatestSeq() int64 {
	return logStreamHub.latestSeq()
}

// streamLineWriter 把写入的字节按行切开后投递到日志流。
// gin 的访问日志与 logger.LogXxx 都是一整行一次 Write，这里仍按行缓冲以兼容
// 分片写入（例如启动横幅的彩色片段）。
type streamLineWriter struct {
	mu      sync.Mutex
	pending []byte
}

func (w *streamLineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if len(p) == 0 {
		return 0, nil
	}
	w.pending = append(w.pending, p...)
	for {
		idx := bytes.IndexByte(w.pending, '\n')
		if idx < 0 {
			break
		}
		raw := w.pending[:idx]
		// 复制一份再切走，避免和后续 append 复用的底层数组纠缠。
		line := strings.TrimRight(string(append([]byte(nil), raw...)), "\r")
		w.pending = w.pending[idx+1:]
		if line == "" {
			continue
		}
		if len(line) > streamMaxLineBytes {
			line = line[:streamMaxLineBytes] + " …"
		}
		logStreamHub.publish(parseStreamLine(line))
	}
	if len(w.pending) > streamMaxPartialBytes {
		w.pending = w.pending[:0]
	}
	return len(p), nil
}

var (
	streamStdoutWriter = &streamLineWriter{}
	streamStderrWriter = &streamLineWriter{}
)

// InitLogStream 把日志流 tee 进标准输出/错误。必须在 logger.SetupLogger 之前调用，
// SetupLogger 在写日志文件时也会把这两个 writer 一并串进去。
func InitLogStream() {
	common.LogWriterMu.Lock()
	defer common.LogWriterMu.Unlock()
	gin.DefaultWriter = io.MultiWriter(os.Stdout, streamStdoutWriter)
	gin.DefaultErrorWriter = io.MultiWriter(os.Stderr, streamStderrWriter)
}

// StreamWriters 返回日志流的 tee writer，供 SetupLogger 在轮转日志文件时复用。
func StreamWriters() (stdout io.Writer, stderr io.Writer) {
	return streamStdoutWriter, streamStderrWriter
}

// parseStreamLine 解析一行服务端日志，尽量还原结构化字段供前端着色。
//
// 支持的格式：
//
//	[INFO] 2026/11/13 - 12:00:00 | <request_id> | message
//	[GIN]  2026/11/13 - 12:00:00 | <tag> | <request_id> | 200 |  1.2ms | <ip> | GET /api/x
//	[SYS]  2026/11/13 - 12:00:00 | message
//	其余（panic 堆栈、启动横幅）按无级别行处理。
func parseStreamLine(raw string) StreamLine {
	line := stripANSI(raw)
	line = strings.TrimRight(line, " ")
	streamLine := StreamLine{Level: "LOG", Message: line}
	if line == "" {
		return streamLine
	}

	rest := line
	if level, remaining, ok := splitStreamLevel(line); ok {
		streamLine.Level = level
		rest = remaining
	}

	ts, rest := splitStreamTimestamp(rest)
	streamLine.TS = ts

	if streamLine.Level == "GIN" && ts != "" {
		if parts := strings.SplitN(rest, " | ", 6); len(parts) == 6 {
			tag := strings.TrimSpace(parts[0])
			requestID := strings.TrimSpace(parts[1])
			// 通用 web/api 路由标签没有信息量，只在 relay 等业务路由上展示。
			if tag != "web" && tag != "api" {
				streamLine.Tag = tag
			}
			if requestID != "" && requestID != "<nil>" {
				streamLine.RequestID = requestID
			}
			if status, err := strconv.Atoi(strings.TrimSpace(parts[2])); err == nil {
				streamLine.Status = status
			}
			streamLine.Latency = strings.TrimSpace(parts[3])
			streamLine.ClientIP = strings.TrimSpace(parts[4])
			streamLine.Message = strings.TrimSpace(parts[5])
			return streamLine
		}
	}

	// 应用日志：`<request_id> | message`，请求号单独拿出来展示。
	switch streamLine.Level {
	case "INFO", "WARN", "ERR", "DEBUG":
		if id, msg, ok := strings.Cut(rest, " | "); ok {
			id = strings.TrimSpace(id)
			if id != "" && id != "SYSTEM" && id != "<nil>" {
				streamLine.RequestID = id
			}
			rest = msg
		}
	}

	streamLine.Message = rest
	return streamLine
}

// splitStreamLevel 拆出开头的 [LEVEL] 前缀。
func splitStreamLevel(line string) (level string, rest string, ok bool) {
	if len(line) < 3 || line[0] != '[' {
		return "", line, false
	}
	end := strings.IndexByte(line, ']')
	if end < 2 || end > 32 {
		return "", line, false
	}
	token := line[1:end]
	if !isStreamLevelToken(token) {
		return "", line, false
	}
	rest = line[end+1:]
	if strings.HasPrefix(rest, " ") {
		rest = rest[1:]
	}
	return normalizeStreamLevel(token), rest, true
}

func isStreamLevelToken(token string) bool {
	for i := 0; i < len(token); i++ {
		ch := token[i]
		if ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' {
			continue
		}
		if ch >= '0' && ch <= '9' || ch == '-' || ch == '_' {
			continue
		}
		return false
	}
	return true
}

// normalizeStreamLevel 收敛级别名。[GIN-debug] 也要归到 GIN，并保留原始标记。
func normalizeStreamLevel(token string) string {
	upper := strings.ToUpper(token)
	if strings.HasPrefix(upper, "GIN") {
		return "GIN"
	}
	switch upper {
	case "INFO", "WARN", "ERR", "DEBUG", "SYS", "FATAL", "ERROR":
		if upper == "ERROR" {
			return "ERR"
		}
		return upper
	}
	if len(upper) > 12 {
		return upper[:12]
	}
	return upper
}

const streamTimestampLayout = "2006/01/02 - 15:04:05"

// splitStreamTimestamp 拆出紧随级别的时间戳。解析失败时原样返回。
func splitStreamTimestamp(rest string) (ts string, remaining string) {
	if len(rest) < len(streamTimestampLayout) {
		return "", rest
	}
	candidate := rest[:len(streamTimestampLayout)]
	if _, err := time.Parse(streamTimestampLayout, candidate); err != nil {
		return "", rest
	}
	remaining = strings.TrimPrefix(rest[len(streamTimestampLayout):], " | ")
	return candidate, remaining
}

// stripANSI 去掉终端配色转义，前端按级别重新着色。
func stripANSI(line string) string {
	if !strings.ContainsRune(line, 0x1b) {
		return line
	}
	var out strings.Builder
	out.Grow(len(line))
	for i := 0; i < len(line); i++ {
		if line[i] != 0x1b {
			out.WriteByte(line[i])
			continue
		}
		if i+1 < len(line) && line[i+1] == '[' {
			i += 2
			for i < len(line) && (line[i] < 'A' || line[i] > 'Z') && (line[i] < 'a' || line[i] > 'z') {
				i++
			}
			continue
		}
		i++
	}
	return out.String()
}
