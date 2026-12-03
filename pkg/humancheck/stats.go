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
package humancheck

import (
	"cmp"
	"slices"
	"sync"
	"time"
)

const (
	// statsBuckets 是小时桶数量，决定了统计窗口的上限（24 小时）。
	statsBuckets = 24
	// maxTrackedIPs 限制单个小时桶里跟踪的 IP 数量，防止被随机 IP 刷爆内存。
	maxTrackedIPs = 512
	// topIPLimit 是「拒绝最多的 IP」返回条数。
	topIPLimit = 5
)

// Outcome 是一次校验的结果，交给统计模块记账。
type Outcome struct {
	Action   string
	Reason   string
	Passed   bool
	Observed bool
	IP       string
}

// ActionStats 是按动作分组的通过 / 拒绝计数。
type ActionStats struct {
	Action   string `json:"action"`
	Passed   int64  `json:"passed"`
	Rejected int64  `json:"rejected"`
}

// ReasonStats 是按原因分组的拒绝计数。
type ReasonStats struct {
	Reason string `json:"reason"`
	Count  int64  `json:"count"`
}

// IPStats 是单个客户端的通过 / 拒绝计数。
type IPStats struct {
	IP       string `json:"ip"`
	Passed   int64  `json:"passed"`
	Rejected int64  `json:"rejected"`
}

// Stats 是管理页面展示的聚合结果。
type Stats struct {
	WindowHours int           `json:"window_hours"`
	Passed      int64         `json:"passed"`
	Rejected    int64         `json:"rejected"`
	Observed    int64         `json:"observed"`
	ByAction    []ActionStats `json:"by_action"`
	ByReason    []ReasonStats `json:"by_reason"`
	TopIPs      []IPStats     `json:"top_ips"`
	StartedAt   int64         `json:"started_at"`
}

type counter struct {
	passed   int64
	rejected int64
}

type hourBucket struct {
	hour     int64
	passed   int64
	rejected int64
	observed int64
	byAction map[string]*counter
	byReason map[string]int64
	byIP     map[string]*counter
}

// Recorder 是只存在内存里的按小时滚动计数。进程重启后从零开始，这是有意
// 为之：这层数据只用于观察拦截效果，不值得为它建表。
type Recorder struct {
	mu        sync.Mutex
	buckets   [statsBuckets]hourBucket
	startedAt int64
}

var defaultRecorder = NewRecorder()

// NewRecorder 创建一个空的统计器；生产用包级默认实例，测试用独立实例。
func NewRecorder() *Recorder {
	return &Recorder{startedAt: time.Now().Unix()}
}

// Record 用包级默认统计器记账。
func Record(outcome Outcome) {
	defaultRecorder.Record(outcome)
}

// Snapshot 用包级默认统计器取快照。
func Snapshot(hours int) Stats {
	return defaultRecorder.Snapshot(hours)
}

// Record 记一次校验结果。
func (r *Recorder) Record(outcome Outcome) {
	r.mu.Lock()
	defer r.mu.Unlock()
	hour := time.Now().Unix() / 3600
	bucket := &r.buckets[hour%statsBuckets]
	if bucket.hour != hour {
		*bucket = hourBucket{
			hour:     hour,
			byAction: make(map[string]*counter),
			byReason: make(map[string]int64),
			byIP:     make(map[string]*counter),
		}
	}
	if outcome.Passed {
		bucket.passed++
	} else {
		bucket.rejected++
		if outcome.Observed {
			bucket.observed++
		}
		bucket.byReason[outcome.Reason]++
	}
	if outcome.Action != "" {
		action := bucket.byAction[outcome.Action]
		if action == nil {
			action = &counter{}
			bucket.byAction[outcome.Action] = action
		}
		if outcome.Passed {
			action.passed++
		} else {
			action.rejected++
		}
	}
	if outcome.IP == "" {
		return
	}
	ip := bucket.byIP[outcome.IP]
	if ip == nil {
		if len(bucket.byIP) >= maxTrackedIPs {
			return
		}
		ip = &counter{}
		bucket.byIP[outcome.IP] = ip
	}
	if outcome.Passed {
		ip.passed++
	} else {
		ip.rejected++
	}
}

// Snapshot 聚合最近 hours 小时的计数。窗口上限就是小时桶数量。
func (r *Recorder) Snapshot(hours int) Stats {
	hours = min(max(hours, 1), statsBuckets)
	r.mu.Lock()
	defer r.mu.Unlock()
	currentHour := time.Now().Unix() / 3600
	result := Stats{
		WindowHours: hours,
		ByAction:    make([]ActionStats, 0),
		ByReason:    make([]ReasonStats, 0),
		TopIPs:      make([]IPStats, 0),
		StartedAt:   r.startedAt,
	}
	actions := make(map[string]*counter)
	reasons := make(map[string]int64)
	ips := make(map[string]*counter)
	for offset := range hours {
		hour := currentHour - int64(offset)
		bucket := &r.buckets[hour%statsBuckets]
		if bucket.hour != hour {
			continue
		}
		result.Passed += bucket.passed
		result.Rejected += bucket.rejected
		result.Observed += bucket.observed
		for key, value := range bucket.byAction {
			mergeCounter(actions, key, value)
		}
		for key, value := range bucket.byReason {
			reasons[key] += value
		}
		for key, value := range bucket.byIP {
			mergeCounter(ips, key, value)
		}
	}
	for key, value := range actions {
		result.ByAction = append(result.ByAction, ActionStats{Action: key, Passed: value.passed, Rejected: value.rejected})
	}
	for key, value := range reasons {
		result.ByReason = append(result.ByReason, ReasonStats{Reason: key, Count: value})
	}
	slices.SortFunc(result.ByAction, func(a, b ActionStats) int {
		return cmp.Or(
			cmp.Compare(b.Passed+b.Rejected, a.Passed+a.Rejected),
			cmp.Compare(a.Action, b.Action),
		)
	})
	slices.SortFunc(result.ByReason, func(a, b ReasonStats) int {
		return cmp.Or(
			cmp.Compare(b.Count, a.Count),
			cmp.Compare(a.Reason, b.Reason),
		)
	})
	topIPs := make([]IPStats, 0, min(len(ips), topIPLimit))
	for key, value := range ips {
		if value.rejected == 0 {
			continue
		}
		topIPs = append(topIPs, IPStats{IP: key, Passed: value.passed, Rejected: value.rejected})
	}
	slices.SortFunc(topIPs, func(a, b IPStats) int {
		return cmp.Or(
			cmp.Compare(b.Rejected, a.Rejected),
			cmp.Compare(b.Passed, a.Passed),
			cmp.Compare(a.IP, b.IP),
		)
	})
	result.TopIPs = topIPs[:min(topIPLimit, len(topIPs))]
	return result
}

func mergeCounter(target map[string]*counter, key string, value *counter) {
	existing := target[key]
	if existing == nil {
		existing = &counter{}
		target[key] = existing
	}
	existing.passed += value.passed
	existing.rejected += value.rejected
}
