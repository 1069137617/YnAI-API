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
	"io"
	"sync"
	"time"
)

// BandwidthChunkBytes 是限速的最小计量粒度。一次大写入会被切成这么多字节的
// 小块分别排队，避免几 MB 的响应被当成一个令牌包整块放行。
const BandwidthChunkBytes = 32 * 1024

// BandwidthLimitConfig 描述网关的出入带宽上限，单位 Mbps（1 Mbps = 125000 字节/秒）。
// 某个方向取 0 表示该方向不限速，Enabled 为 false 时两个方向都不限速。
type BandwidthLimitConfig struct {
	// Enabled 总开关
	Enabled bool
	// UpMbps 上行（从客户端读取请求体）的最高速率
	UpMbps float64
	// DownMbps 下行（向客户端写响应）的最高速率
	DownMbps float64
}

var (
	bandwidthLimitMu     sync.RWMutex
	bandwidthLimitConfig BandwidthLimitConfig
	bandwidthUpLimiter   *BandwidthLimiter
	bandwidthDownLimiter *BandwidthLimiter
)

// SetBandwidthLimitConfig 更新带宽限制配置，并按新的速率重建限速器。重建会让
// 已经在途的请求也立刻按新速率计数（旧限速器没人再引用后自然回收）。
func SetBandwidthLimitConfig(cfg BandwidthLimitConfig) {
	up := newLimiterForMbps(cfg.UpMbps)
	down := newLimiterForMbps(cfg.DownMbps)
	bandwidthLimitMu.Lock()
	defer bandwidthLimitMu.Unlock()
	bandwidthLimitConfig = cfg
	bandwidthUpLimiter = up
	bandwidthDownLimiter = down
}

// GetBandwidthLimitConfig 返回当前配置的副本，供界面回显。
func GetBandwidthLimitConfig() BandwidthLimitConfig {
	bandwidthLimitMu.RLock()
	defer bandwidthLimitMu.RUnlock()
	return bandwidthLimitConfig
}

// GetBandwidthLimiters 返回当前生效的上下行限速器。总开关关闭、或某个方向配置
// 为 0 时对应返回 nil，调用方据此决定是否包裹读写。
func GetBandwidthLimiters() (up *BandwidthLimiter, down *BandwidthLimiter) {
	bandwidthLimitMu.RLock()
	defer bandwidthLimitMu.RUnlock()
	if !bandwidthLimitConfig.Enabled {
		return nil, nil
	}
	return bandwidthUpLimiter, bandwidthDownLimiter
}

// newLimiterForMbps 把 Mbps 换算成字节/秒限速器，非正数表示不限速。
func newLimiterForMbps(mbps float64) *BandwidthLimiter {
	if mbps <= 0 {
		return nil
	}
	return NewBandwidthLimiter(mbps * 1e6 / 8)
}

// BandwidthLimiter 是进程级共享的令牌桶限速器：所有并发请求共用同一份额度，
// 因此限制的是整机吞吐而不是单条连接。额度允许透支为负，透支部分由后来的
// 调用方按速率排队等待，从而让排队顺序与真实带宽占用一致。
type BandwidthLimiter struct {
	mu     sync.Mutex
	rate   float64 // 每秒字节数
	burst  float64 // 允许瞬时积累的最大额度
	tokens float64
	last   time.Time
}

// NewBandwidthLimiter 按每秒字节数创建限速器。burst 取 250ms 的额度，并夹在
// [一个计量块, 1MiB] 之间：太低会让小响应也被逐块卡住，太高等于放宽瞬时速率。
func NewBandwidthLimiter(bytesPerSecond float64) *BandwidthLimiter {
	if bytesPerSecond <= 0 {
		return nil
	}
	burst := bytesPerSecond / 4
	if burst < BandwidthChunkBytes {
		burst = BandwidthChunkBytes
	}
	if burst > 1<<20 {
		burst = 1 << 20
	}
	return &BandwidthLimiter{
		rate:   bytesPerSecond,
		burst:  burst,
		tokens: burst,
		last:   time.Now(),
	}
}

// Wait 为 n 个字节排队，返回时额度已经预留好，调用方可以立即发送这批字节。
func (l *BandwidthLimiter) Wait(n int) {
	if l == nil || n <= 0 {
		return
	}
	if wait := l.Reserve(n); wait > 0 {
		time.Sleep(wait)
	}
}

// Rate 返回限速器的字节/秒速率，便于日志与测试断言。
func (l *BandwidthLimiter) Rate() float64 {
	if l == nil {
		return 0
	}
	return l.rate
}

// Reserve 为 n 个字节扣减额度并返回需要等待的时长，不真正睡眠；上层想自己
// 调度等待时可以直接用它，测试也据此断言排队的节奏。
func (l *BandwidthLimiter) Reserve(n int) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.tokens += now.Sub(l.last).Seconds() * l.rate
	if l.tokens > l.burst {
		l.tokens = l.burst
	}
	l.last = now
	l.tokens -= float64(n)
	if l.tokens >= 0 {
		return 0
	}
	return time.Duration(-l.tokens / l.rate * float64(time.Second))
}

// BandwidthLimitedReader 限制从客户端读取请求体的速度（上行限速）。它按实际
// 读到的字节数排队，因此不会给很小的请求体平白增加等待。
type BandwidthLimitedReader struct {
	reader  io.ReadCloser
	limiter *BandwidthLimiter
}

// NewBandwidthLimitedReader 用限速器包裹请求体。
func NewBandwidthLimitedReader(reader io.ReadCloser, limiter *BandwidthLimiter) io.ReadCloser {
	if reader == nil || limiter == nil {
		return reader
	}
	return &BandwidthLimitedReader{reader: reader, limiter: limiter}
}

// Read 实现 io.Reader：单次最多读一个计量块，读完按实际字节数排队。
func (r *BandwidthLimitedReader) Read(p []byte) (int, error) {
	if len(p) > BandwidthChunkBytes {
		p = p[:BandwidthChunkBytes]
	}
	n, err := r.reader.Read(p)
	if n > 0 {
		r.limiter.Wait(n)
	}
	return n, err
}

// Close 关闭底层请求体。
func (r *BandwidthLimitedReader) Close() error {
	return r.reader.Close()
}
