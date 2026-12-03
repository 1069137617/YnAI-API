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
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
)

// 受保护的动作名，必须与 human_check_setting 里的常量一致。
const (
	ActionLogin         = "login"
	ActionRegister      = "register"
	ActionSendEmail     = "send_email"
	ActionResetPassword = "reset_password"
)

// 拒绝原因，同时是统计口径。客户端只拿到一句通用提示，具体原因只落统计。
const (
	ReasonMissing          = "missing"
	ReasonMalformed        = "malformed"
	ReasonUnknown          = "unknown"
	ReasonExpired          = "expired"
	ReasonReused           = "reused"
	ReasonIPMismatch       = "ip_mismatch"
	ReasonActionMismatch   = "action_mismatch"
	ReasonInsufficientWork = "insufficient_work"
	ReasonAttemptsExceeded = "attempts_exceeded"
)

// Algorithm 是挑战的求解算法标识，前端据此选择实现。
const Algorithm = "sha256-hex-prefix"

const (
	// maxAttempts 限制同一挑战被反复试错，防止拿它当免费的哈希预算。
	maxAttempts = 8
	// maxPending 限制内存里的待验证挑战数量，避免被刷爆。
	maxPending = 50000
	// maxUsed 记录最近一次已消费的挑战 ID，用于把重放和伪造区分开。
	maxUsed = 50000
	// maxNonceLength 是最长十进制 nonce，超过即视为格式错误。
	maxNonceLength = 15
	// challengeIDLength 是 ID 的十六进制长度，校验时用来快速排除畸形令牌。
	challengeIDLength = 32
)

// ErrStoreFull 表示待验证挑战已到上限，通常意味着正在被刷。
var ErrStoreFull = errors.New("too many pending human check challenges")

// Challenge 是返回给浏览器的挑战；服务端额外保存动作、IP 和过期时间。
type Challenge struct {
	ID         string `json:"id"`
	Seed       string `json:"seed"`
	Difficulty int    `json:"difficulty"`
	ExpiresIn  int    `json:"expires_in"`
	Algorithm  string `json:"algorithm"`
}

type pending struct {
	seed       string
	difficulty int
	action     string
	ip         string
	expiresAt  time.Time
	attempts   int
}

type challengeStore struct {
	mu        sync.Mutex
	items     map[string]*pending
	used      map[string]time.Time
	lastSweep time.Time
}

var defaultStore = newChallengeStore()

func newChallengeStore() *challengeStore {
	return &challengeStore{
		items: make(map[string]*pending),
		used:  make(map[string]time.Time),
	}
}

// Issue 为一次动作签发挑战，使用包级默认存储。
func Issue(action, ip string, difficulty int, ttl time.Duration) (*Challenge, error) {
	return defaultStore.Issue(action, ip, difficulty, ttl)
}

// Verify 用包级默认存储校验令牌 <id>.<nonce>。
func Verify(action, ip, token string) (bool, string) {
	return defaultStore.Verify(action, ip, token)
}

// Issue 签发挑战。ip 与 action 都会参与后续校验，因此同一挑战不能换 IP、
// 换入口使用。
func (s *challengeStore) Issue(action, ip string, difficulty int, ttl time.Duration) (*Challenge, error) {
	seed, err := randomHex(16)
	if err != nil {
		return nil, err
	}
	id, err := randomHex(16)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.sweepLocked(now)
	if len(s.items) >= maxPending {
		return nil, ErrStoreFull
	}
	s.items[id] = &pending{
		seed:       seed,
		difficulty: difficulty,
		action:     action,
		ip:         ip,
		expiresAt:  now.Add(ttl),
	}
	return &Challenge{
		ID:         id,
		Seed:       seed,
		Difficulty: difficulty,
		ExpiresIn:  int(ttl.Seconds()),
		Algorithm:  Algorithm,
	}, nil
}

// Verify 校验令牌 <id>.<nonce>。成功即作废，失败保留至多 maxAttempts 次。
func (s *challengeStore) Verify(action, ip, token string) (bool, string) {
	if token == "" {
		return false, ReasonMissing
	}
	id, nonce, ok := strings.Cut(token, ".")
	if !ok || len(id) != challengeIDLength || !isDecimal(nonce) {
		return false, ReasonMalformed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if usedUntil, seen := s.used[id]; seen {
		if now.Before(usedUntil) {
			return false, ReasonReused
		}
		delete(s.used, id)
	}
	item, ok := s.items[id]
	if !ok {
		return false, ReasonUnknown
	}
	if now.After(item.expiresAt) {
		delete(s.items, id)
		return false, ReasonExpired
	}
	if item.action != action {
		return false, ReasonActionMismatch
	}
	if item.ip != ip {
		return false, ReasonIPMismatch
	}
	if !solves(item.seed, item.difficulty, nonce) {
		item.attempts++
		if item.attempts >= maxAttempts {
			delete(s.items, id)
			return false, ReasonAttemptsExceeded
		}
		return false, ReasonInsufficientWork
	}
	delete(s.items, id)
	s.markUsedLocked(id, item.expiresAt, now)
	return true, ""
}

// sweepLocked 清掉过期条目。只在持锁时调用。
func (s *challengeStore) sweepLocked(now time.Time) {
	if now.Sub(s.lastSweep) < time.Minute {
		return
	}
	s.lastSweep = now
	for id, item := range s.items {
		if now.After(item.expiresAt) {
			delete(s.items, id)
		}
	}
	for id, expiresAt := range s.used {
		if now.After(expiresAt) {
			delete(s.used, id)
		}
	}
}

// markUsedLocked 记住刚消费的 ID，让重放能报 reused 而不是 unknown。
// used 只是诊断用的墓碑，超过上限时整表丢弃，不影响安全性。
func (s *challengeStore) markUsedLocked(id string, expiresAt, now time.Time) {
	if len(s.used) >= maxUsed {
		s.used = make(map[string]time.Time)
	}
	s.used[id] = expiresAt
	if s.lastSweep.IsZero() {
		s.lastSweep = now
	}
}

// solves 判断 sha256(seed:nonce) 的十六进制摘要是否以 difficulty 个 0 开头。
func solves(seed string, difficulty int, nonce string) bool {
	if difficulty <= 0 {
		return true
	}
	if difficulty > 64 {
		return false
	}
	sum := sha256.Sum256([]byte(seed + ":" + nonce))
	digest := hex.EncodeToString(sum[:])
	return strings.HasPrefix(digest, strings.Repeat("0", difficulty))
}

func isDecimal(value string) bool {
	if value == "" || len(value) > maxNonceLength {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func randomHex(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
