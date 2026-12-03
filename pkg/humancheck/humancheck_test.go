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
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// solveNonce 找出满足前导零要求的 nonce，模拟浏览器端的求解。
func solveNonce(t *testing.T, seed string, difficulty int) string {
	t.Helper()
	for nonce := range 200000 {
		value := strconv.Itoa(nonce)
		if solves(seed, difficulty, value) {
			return value
		}
	}
	require.FailNow(t, "无法求出 nonce", "seed=%s difficulty=%d", seed, difficulty)
	return ""
}

// failingNonce 找出一个刻意不满足要求的 nonce。
func failingNonce(t *testing.T, seed string, difficulty int) string {
	t.Helper()
	for nonce := range 1000 {
		value := strconv.Itoa(nonce)
		if !solves(seed, difficulty, value) {
			return value
		}
	}
	require.FailNow(t, "找不到失败的 nonce", "seed=%s difficulty=%d", seed, difficulty)
	return ""
}

func TestChallengeVerifyLifecycle(t *testing.T) {
	store := newChallengeStore()
	challenge, err := store.Issue(ActionLogin, "203.0.113.9", 2, 2*time.Minute)
	require.NoError(t, err)
	require.Equal(t, Algorithm, challenge.Algorithm)
	require.Equal(t, 120, challenge.ExpiresIn)
	require.Len(t, challenge.ID, challengeIDLength)

	token := challenge.ID + "." + solveNonce(t, challenge.Seed, challenge.Difficulty)
	passed, reason := store.Verify(ActionLogin, "203.0.113.9", token)
	require.True(t, passed)
	require.Empty(t, reason)

	// 一次性：同一令牌不能再用，而且必须报 reused 而不是 unknown。
	passed, reason = store.Verify(ActionLogin, "203.0.113.9", token)
	require.False(t, passed)
	require.Equal(t, ReasonReused, reason)
}

func TestChallengeVerifyRejections(t *testing.T) {
	validIP := "203.0.113.9"
	cases := []struct {
		name   string
		action string
		setup  func(t *testing.T, store *challengeStore) (action, ip, token string)
		reason string
	}{
		{
			name: "缺少令牌",
			setup: func(t *testing.T, store *challengeStore) (string, string, string) {
				return ActionLogin, validIP, ""
			},
			reason: ReasonMissing,
		},
		{
			name: "令牌格式错误",
			setup: func(t *testing.T, store *challengeStore) (string, string, string) {
				return ActionLogin, validIP, "not-a-token"
			},
			reason: ReasonMalformed,
		},
		{
			name: "nonce 非十进制",
			setup: func(t *testing.T, store *challengeStore) (string, string, string) {
				challenge, err := store.Issue(ActionLogin, validIP, 1, time.Minute)
				require.NoError(t, err)
				return ActionLogin, validIP, challenge.ID + ".0x10"
			},
			reason: ReasonMalformed,
		},
		{
			name: "未知挑战",
			setup: func(t *testing.T, store *challengeStore) (string, string, string) {
				return ActionLogin, validIP, "0123456789abcdef0123456789abcdef.1"
			},
			reason: ReasonUnknown,
		},
		{
			name: "动作不匹配",
			setup: func(t *testing.T, store *challengeStore) (string, string, string) {
				challenge, err := store.Issue(ActionLogin, validIP, 1, time.Minute)
				require.NoError(t, err)
				return ActionRegister, validIP, challenge.ID + "." + solveNonce(t, challenge.Seed, challenge.Difficulty)
			},
			reason: ReasonActionMismatch,
		},
		{
			name: "IP 不匹配",
			setup: func(t *testing.T, store *challengeStore) (string, string, string) {
				challenge, err := store.Issue(ActionLogin, validIP, 1, time.Minute)
				require.NoError(t, err)
				return ActionLogin, "198.51.100.7", challenge.ID + "." + solveNonce(t, challenge.Seed, challenge.Difficulty)
			},
			reason: ReasonIPMismatch,
		},
		{
			name: "挑战已过期",
			setup: func(t *testing.T, store *challengeStore) (string, string, string) {
				challenge, err := store.Issue(ActionLogin, validIP, 1, -time.Second)
				require.NoError(t, err)
				return ActionLogin, validIP, challenge.ID + "." + solveNonce(t, challenge.Seed, challenge.Difficulty)
			},
			reason: ReasonExpired,
		},
		{
			name: "算力不足",
			setup: func(t *testing.T, store *challengeStore) (string, string, string) {
				challenge, err := store.Issue(ActionLogin, validIP, 4, time.Minute)
				require.NoError(t, err)
				return ActionLogin, validIP, challenge.ID + "." + failingNonce(t, challenge.Seed, challenge.Difficulty)
			},
			reason: ReasonInsufficientWork,
		},
		{
			name: "试错次数耗尽",
			setup: func(t *testing.T, store *challengeStore) (string, string, string) {
				challenge, err := store.Issue(ActionLogin, validIP, 4, time.Minute)
				require.NoError(t, err)
				token := challenge.ID + "." + failingNonce(t, challenge.Seed, challenge.Difficulty)
				for range maxAttempts - 1 {
					passed, reason := store.Verify(ActionLogin, validIP, token)
					require.False(t, passed)
					require.Equal(t, ReasonInsufficientWork, reason)
				}
				return ActionLogin, validIP, token
			},
			reason: ReasonAttemptsExceeded,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			store := newChallengeStore()
			action, ip, token := testCase.setup(t, store)
			passed, reason := store.Verify(action, ip, token)
			assert.False(t, passed)
			assert.Equal(t, testCase.reason, reason)
		})
	}
}

func TestSnapshotAggregatesOutcomes(t *testing.T) {
	recorder := NewRecorder()
	recorder.Record(Outcome{Action: ActionLogin, Passed: true, IP: "203.0.113.9"})
	recorder.Record(Outcome{Action: ActionLogin, Passed: true, IP: "203.0.113.9"})
	recorder.Record(Outcome{Action: ActionLogin, Reason: ReasonMissing, IP: "198.51.100.7", Observed: true})
	recorder.Record(Outcome{Action: ActionRegister, Reason: ReasonInsufficientWork, IP: "198.51.100.7"})
	recorder.Record(Outcome{Action: ActionRegister, Reason: ReasonInsufficientWork, IP: "198.51.100.7"})

	stats := recorder.Snapshot(24)
	assert.Equal(t, 24, stats.WindowHours)
	assert.Equal(t, int64(2), stats.Passed)
	assert.Equal(t, int64(3), stats.Rejected)
	assert.Equal(t, int64(1), stats.Observed)
	// 登录 3 次（2 通过 1 拒绝）多于注册 2 次，因此排在前面。
	require.Len(t, stats.ByAction, 2)
	assert.Equal(t, ActionLogin, stats.ByAction[0].Action)
	assert.Equal(t, int64(2), stats.ByAction[0].Passed)
	assert.Equal(t, int64(1), stats.ByAction[0].Rejected)
	assert.Equal(t, ActionRegister, stats.ByAction[1].Action)
	assert.Equal(t, int64(0), stats.ByAction[1].Passed)
	assert.Equal(t, int64(2), stats.ByAction[1].Rejected)
	require.Len(t, stats.ByReason, 2)
	assert.Equal(t, ReasonInsufficientWork, stats.ByReason[0].Reason)
	assert.Equal(t, int64(2), stats.ByReason[0].Count)
	require.NotEmpty(t, stats.TopIPs)
	assert.Equal(t, "198.51.100.7", stats.TopIPs[0].IP)
	assert.Equal(t, int64(3), stats.TopIPs[0].Rejected)
}

// 窗口上限固定为小时桶数量，超出的取值应被夹住而不是越界。
func TestSnapshotClampsWindow(t *testing.T) {
	recorder := NewRecorder()
	assert.Equal(t, 1, recorder.Snapshot(0).WindowHours)
	assert.Equal(t, statsBuckets, recorder.Snapshot(1000).WindowHours)
}
