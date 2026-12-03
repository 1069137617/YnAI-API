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
package waf

import (
	"sync"
	"time"
)

// limitState 保存每 IP 的 CC 计数。它随运行时快照一起重建，因此保存一次配置
// 会重置当前窗口；封禁名单不在这里，见 ban.go 的进程级共享状态。
type limitState struct {
	mu          sync.Mutex
	rates       map[string]*rateEntry
	inflight    map[string]int
	lastCleanup time.Time
}

type rateEntry struct {
	windowStart time.Time
	count       int
}

func newLimitState() *limitState {
	return &limitState{
		rates:    make(map[string]*rateEntry),
		inflight: make(map[string]int),
	}
}

// rateExceeded 累加一个固定窗口内的请求数；超限时返回建议的 Retry-After 秒数。
func (s *limitState) rateExceeded(ip string, limit int, window time.Duration, now time.Time) (bool, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanupLocked(now, window)

	entry := s.rates[ip]
	if entry == nil || now.Sub(entry.windowStart) >= window {
		entry = &rateEntry{windowStart: now}
		s.rates[ip] = entry
	}
	entry.count++
	if entry.count <= limit {
		return false, 0
	}
	retryAfter := int(window.Seconds() - now.Sub(entry.windowStart).Seconds())
	if retryAfter < 1 {
		retryAfter = 1
	}
	return true, retryAfter
}

// acquireInflight 占用一个并发名额。超限时返回 nil 与 true，调用方不得再
// 调用 release；成功时返回的 release 必须且只能调用一次。
func (s *limitState) acquireInflight(ip string, limit int) (func(), bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	current := s.inflight[ip]
	if current >= limit {
		return nil, true
	}
	s.inflight[ip] = current + 1
	released := false
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if released {
			return
		}
		released = true
		if s.inflight[ip] <= 1 {
			delete(s.inflight, ip)
			return
		}
		s.inflight[ip]--
	}, false
}

// cleanupLocked 清理两窗之前的速率记录和已归零的并发记录。调用方必须已持有锁。
func (s *limitState) cleanupLocked(now time.Time, window time.Duration) {
	if now.Sub(s.lastCleanup) < 5*time.Minute {
		return
	}
	s.lastCleanup = now
	for ip, entry := range s.rates {
		if now.Sub(entry.windowStart) > 2*window {
			delete(s.rates, ip)
		}
	}
	for ip, count := range s.inflight {
		if count == 0 {
			delete(s.inflight, ip)
		}
	}
	// 极端情况下（大量伪造源地址）兜底清空，内存优先。
	if len(s.rates) > 100000 {
		clear(s.rates)
	}
}
