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
	"sort"
	"strconv"
	"sync"
	"time"
)

// RuleAutoBan 是自动封禁拦截请求时使用的规则 ID。它不参与内置规则开关：
// 只要打开自动封禁，封禁期内该 IP 的所有请求都直接 403。
const RuleAutoBan = "ip_banned"

// banMaxEntries 是内存里封禁条目的上限，防止伪造源地址把内存刷爆。
const banMaxEntries = 50000

// Ban 是一条生效中的封禁，供管理接口展示。
type Ban struct {
	Ip         string `json:"ip"`
	Since      int64  `json:"since"`
	ExpiresAt  int64  `json:"expires_at"`
	Hits       int    `json:"hits"`
	Blocked    int64  `json:"blocked"`
	LastRuleId string `json:"last_rule_id"`
	LastPath   string `json:"last_path"`
	LastSeenAt int64  `json:"last_seen_at"`
}

// attackCounter 是单个 IP 在一个计数窗口内的命中次数。
type attackCounter struct {
	windowStart time.Time
	count       int
}

// banEntry 是封禁条目的内部状态；blocked 统计封禁期内被挡下的请求数。
type banEntry struct {
	since      time.Time
	expiresAt  time.Time
	hits       int
	blocked    int64
	lastRuleId string
	lastPath   string
	lastSeenAt time.Time
}

// banState 保存攻击计数与封禁名单。它是进程级共享的：运营每改一项 WAF 设置
// 都会重建运行时快照，如果封禁跟着快照走，保存一次配置就等于给所有人解封。
type banState struct {
	mu          sync.Mutex
	counts      map[string]*attackCounter
	bans        map[string]*banEntry
	lastCleanup time.Time
}

var sharedBanState = newBanState()

func newBanState() *banState {
	return &banState{
		counts: make(map[string]*attackCounter),
		bans:   make(map[string]*banEntry),
	}
}

// record 累计一次攻击命中。达到阈值时建立封禁并返回到期时间；该 IP 已在封禁期
// 内时只刷新最后来源，不重复建条目也不重算时间。
func (s *banState) record(ip, ruleId, path string, threshold int, window, duration time.Duration, now time.Time) (time.Time, bool) {
	if threshold <= 0 || window <= 0 || duration <= 0 {
		return time.Time{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanupLocked(now, window)

	if entry, ok := s.bans[ip]; ok && now.Before(entry.expiresAt) {
		entry.lastRuleId, entry.lastPath, entry.lastSeenAt = ruleId, path, now
		return entry.expiresAt, false
	}

	counter := s.counts[ip]
	if counter == nil || now.Sub(counter.windowStart) >= window {
		counter = &attackCounter{windowStart: now}
		s.counts[ip] = counter
	}
	counter.count++
	if counter.count < threshold {
		return time.Time{}, false
	}
	if len(s.bans) >= banMaxEntries {
		s.evictOldestBanLocked()
	}
	// 触发封禁后清掉计数窗口：解封之后从零开始重新累计。
	hits := counter.count
	delete(s.counts, ip)
	entry := &banEntry{
		since:      now,
		expiresAt:  now.Add(duration),
		hits:       hits,
		lastRuleId: ruleId,
		lastPath:   path,
		lastSeenAt: now,
	}
	s.bans[ip] = entry
	return entry.expiresAt, true
}

// hitBanned 判断该 IP 是否处于封禁期，并累加一次拦截计数。过期条目顺带清理。
func (s *banState) hitBanned(ip, path string, now time.Time) (time.Duration, banEntry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.bans[ip]
	if !ok {
		return 0, banEntry{}, false
	}
	if !now.Before(entry.expiresAt) {
		delete(s.bans, ip)
		return 0, banEntry{}, false
	}
	entry.blocked++
	entry.lastPath, entry.lastSeenAt = path, now
	return entry.expiresAt.Sub(now), *entry, true
}

// snapshot 返回当前生效的封禁，按到期时间从早到晚排序。
func (s *banState) snapshot(now time.Time) []Ban {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Ban, 0, len(s.bans))
	for ip, entry := range s.bans {
		if !now.Before(entry.expiresAt) {
			delete(s.bans, ip)
			continue
		}
		out = append(out, Ban{
			Ip:         ip,
			Since:      entry.since.Unix(),
			ExpiresAt:  entry.expiresAt.Unix(),
			Hits:       entry.hits,
			Blocked:    entry.blocked,
			LastRuleId: entry.lastRuleId,
			LastPath:   truncate(entry.lastPath, 512),
			LastSeenAt: entry.lastSeenAt.Unix(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ExpiresAt == out[j].ExpiresAt {
			return out[i].Ip < out[j].Ip
		}
		return out[i].ExpiresAt < out[j].ExpiresAt
	})
	return out
}

// remove 解除单个 IP 的封禁，同时清掉它的计数窗口。
func (s *banState) remove(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.counts, ip)
	_, ok := s.bans[ip]
	delete(s.bans, ip)
	return ok
}

// clear 清空封禁名单与全部计数，返回清掉的封禁条数。
func (s *banState) clear() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := len(s.bans)
	s.bans = make(map[string]*banEntry)
	s.counts = make(map[string]*attackCounter)
	return count
}

// cleanupLocked 清掉过期封禁和两窗之前的计数。调用方必须已持有锁。
func (s *banState) cleanupLocked(now time.Time, window time.Duration) {
	if now.Sub(s.lastCleanup) < 5*time.Minute {
		return
	}
	s.lastCleanup = now
	for ip, entry := range s.bans {
		if !now.Before(entry.expiresAt) {
			delete(s.bans, ip)
		}
	}
	for ip, counter := range s.counts {
		if now.Sub(counter.windowStart) > 2*window {
			delete(s.counts, ip)
		}
	}
	// 极端情况下（大量伪造源地址）兜底清空，内存优先。
	if len(s.counts) > 100000 {
		clear(s.counts)
	}
}

// evictOldestBanLocked 在封禁条目到顶时腾一个位置，优先踢最早到期的。
func (s *banState) evictOldestBanLocked() {
	var oldestIP string
	var oldest time.Time
	for ip, entry := range s.bans {
		if oldestIP == "" || entry.expiresAt.Before(oldest) {
			oldestIP, oldest = ip, entry.expiresAt
		}
	}
	if oldestIP != "" {
		delete(s.bans, oldestIP)
	}
}

// CheckBan 判断该 IP 是否处于封禁期。封禁期内返回一个 block 命中，中间件据此
// 直接回 403；同时把这次请求计入该封禁的拦截数，运营能看出封禁是否真的起作用。
func (r *Runtime) CheckBan(ip, path string, now time.Time) *Hit {
	if r == nil || !r.banEnabled || r.bans == nil {
		return nil
	}
	addr, ok := parseIP(ip)
	if !ok {
		return nil
	}
	remaining, entry, ok := r.bans.hitBanned(addr.String(), path, now)
	if !ok {
		return nil
	}
	seconds := int(remaining.Seconds())
	if seconds < 1 {
		seconds = 1
	}
	return &Hit{
		RuleID:     RuleAutoBan,
		RuleName:   "IP auto ban",
		Category:   "ban",
		Severity:   "high",
		Matched:    truncate(strconv.Itoa(entry.hits)+" hits", 255),
		Field:      "ip",
		Action:     ActionBlock,
		Status:     StatusBlocked,
		RetryAfter: seconds,
	}
}

// RecordAttack 累计一次规则命中。达到阈值即封禁该 IP，并返回封禁到期时间。
// CC 命中用单独的封禁时长：按 IP 的速率与并发计数很容易被 NAT、多标签页
// 和 HTTP/2 并行加载打满，按攻击规则的时长封禁会误伤正常用户。
func (r *Runtime) RecordAttack(ip, ruleId, path string, now time.Time) (time.Time, bool) {
	if r == nil || !r.banEnabled || r.bans == nil {
		return time.Time{}, false
	}
	duration := r.banDuration
	switch ruleId {
	case RuleRateLimit, RuleConcurrencyLimit:
		duration = r.banCCDuration
	case RuleAutoBan:
		return time.Time{}, false
	}
	addr, ok := parseIP(ip)
	if !ok {
		return time.Time{}, false
	}
	return r.bans.record(addr.String(), ruleId, path, r.banThreshold, r.banWindow, duration, now)
}

// Bans 返回当前生效的封禁列表，供管理接口展示。
func (r *Runtime) Bans(now time.Time) []Ban {
	if r == nil || r.bans == nil {
		return nil
	}
	return r.bans.snapshot(now)
}

// Unban 手动解除某个 IP 的封禁，返回该 IP 之前是否真的在封禁名单里。
func (r *Runtime) Unban(ip string) bool {
	if r == nil || r.bans == nil {
		return false
	}
	addr, ok := parseIP(ip)
	if !ok {
		return false
	}
	return r.bans.remove(addr.String())
}

// ClearBans 清空封禁名单与攻击计数，返回清掉的封禁条数。
func (r *Runtime) ClearBans() int {
	if r == nil || r.bans == nil {
		return 0
	}
	return r.bans.clear()
}
