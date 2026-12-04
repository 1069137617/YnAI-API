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
package service

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func applyChannelAffinityPolicyForTest(t *testing.T, options map[string]string) *operation_setting.ChannelAffinitySetting {
	t.Helper()
	setting := operation_setting.GetChannelAffinitySetting()
	previous := *setting
	t.Cleanup(func() { *setting = previous })
	snapshot, err := model.BuildRequestPolicy(options)
	require.NoError(t, err)
	*setting = snapshot.Affinity
	return setting
}

func newChannelAffinityMigrationContext(t *testing.T, rule operation_setting.ChannelAffinityRule, session string) (*gin.Context, string) {
	t.Helper()
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Request.Header.Set("X-Session", session)
	cacheKey := buildChannelAffinityCacheKeySuffix(rule, "test-model", "default", session)
	// 走一遍真实匹配，填充 cacheKey / TTL / SessionMode 上下文。
	_, _ = GetPreferredChannelByAffinity(ctx, "test-model", "default")
	t.Cleanup(func() { _, _ = getChannelAffinityCache().DeleteMany([]string{cacheKey}) })
	return ctx, cacheKey
}

func TestMigrateChannelAffinityRebindsToSuccessChannel(t *testing.T) {
	setting := applyChannelAffinityPolicyForTest(t, map[string]string{
		"channel_affinity_setting.enabled":             "true",
		"channel_affinity_setting.switch_on_success":   "true",
		"channel_affinity_setting.default_ttl_seconds": "600",
		"channel_affinity_setting.rules":               `[{"name":"session","model_regex":[".*"],"key_sources":[{"type":"request_header","key":"X-Session"}]}]`,
	})
	require.Len(t, setting.Rules, 1)
	ctx, cacheKey := newChannelAffinityMigrationContext(t, setting.Rules[0], t.Name())

	cache := getChannelAffinityCache()
	require.NoError(t, cache.SetWithTTL(cacheKey, 1, time.Minute))

	require.True(t, MigrateChannelAffinity(ctx, 2))
	bound, found, err := cache.Get(cacheKey)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, 2, bound, "会话绑定迁移到重试成功的渠道")

	// 请求结束时的通用记录不能再按规则 TTL 覆盖迁移结果。
	ctx.Set("channel_id", 3)
	RecordChannelAffinity(ctx, 3)
	bound, found, err = cache.Get(cacheKey)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, 2, bound, "迁移后的绑定不会被请求结束时的记录覆盖")
}

func TestMigrateChannelAffinityHonorsSwitchOnSuccessOff(t *testing.T) {
	setting := applyChannelAffinityPolicyForTest(t, map[string]string{
		"channel_affinity_setting.enabled":           "true",
		"channel_affinity_setting.switch_on_success": "false",
		"channel_affinity_setting.rules":             `[{"name":"session","model_regex":[".*"],"key_sources":[{"type":"request_header","key":"X-Session"}]}]`,
	})
	require.Len(t, setting.Rules, 1)
	ctx, cacheKey := newChannelAffinityMigrationContext(t, setting.Rules[0], t.Name())

	cache := getChannelAffinityCache()
	require.NoError(t, cache.SetWithTTL(cacheKey, 1, time.Minute))

	assert.False(t, MigrateChannelAffinity(ctx, 2))
	bound, found, err := cache.Get(cacheKey)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, 1, bound, "开关关闭时不迁移")
}

func TestMigrateChannelAffinitySkipsSameChannel(t *testing.T) {
	setting := applyChannelAffinityPolicyForTest(t, map[string]string{
		"channel_affinity_setting.enabled":           "true",
		"channel_affinity_setting.switch_on_success": "true",
		"channel_affinity_setting.rules":             `[{"name":"session","model_regex":[".*"],"key_sources":[{"type":"request_header","key":"X-Session"}]}]`,
	})
	require.Len(t, setting.Rules, 1)
	ctx, cacheKey := newChannelAffinityMigrationContext(t, setting.Rules[0], t.Name())

	cache := getChannelAffinityCache()
	require.NoError(t, cache.SetWithTTL(cacheKey, 1, time.Minute))

	assert.False(t, MigrateChannelAffinity(ctx, 1), "同渠道重试成功不算迁移")
	assert.False(t, channelAffinityMigrated(ctx), "未迁移时不打标记，请求结束仍按原逻辑续期")
}

func TestMigrateChannelAffinitySkipsSessionModeOff(t *testing.T) {
	setting := applyChannelAffinityPolicyForTest(t, map[string]string{
		"channel_affinity_setting.enabled":           "true",
		"channel_affinity_setting.switch_on_success": "true",
		"channel_affinity_setting.session_mode":      "off",
		"channel_affinity_setting.rules":             `[{"name":"session","model_regex":[".*"],"key_sources":[{"type":"request_header","key":"X-Session"}],"session_mode":"inherit"}]`,
	})
	require.Len(t, setting.Rules, 1)
	ctx, cacheKey := newChannelAffinityMigrationContext(t, setting.Rules[0], t.Name())

	cache := getChannelAffinityCache()
	require.NoError(t, cache.SetWithTTL(cacheKey, 1, time.Minute))

	assert.False(t, MigrateChannelAffinity(ctx, 2))
	bound, found, err := cache.Get(cacheKey)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, 1, bound, "会话模式为 off 时不迁移")
}

func TestMigratedAffinityTTL(t *testing.T) {
	assert.Equal(t, 90*time.Second, migratedAffinityTTL(600, 90*time.Second, true), "继承旧绑定的剩余时间")
	assert.Equal(t, 600*time.Second, migratedAffinityTTL(600, 900*time.Second, true), "剩余时间超过全局值时以全局值封顶")
	assert.Equal(t, 600*time.Second, migratedAffinityTTL(600, 0, false), "读不到剩余时间时用全局值")
	assert.Equal(t, time.Hour, migratedAffinityTTL(0, 0, false), "全局值非法时兜底 1 小时")
}

func TestDefaultGenericSessionRuleBindsChatCompletions(t *testing.T) {
	setting := operation_setting.GetChannelAffinitySetting()
	previous := *setting
	t.Cleanup(func() { *setting = previous })
	require.True(t, setting.Enabled)
	require.Len(t, setting.Rules, 3)
	require.Equal(t, "generic session trace", setting.Rules[2].Name, "通用规则必须排在两条 CLI 规则之后")

	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Request.Header.Set("x-opencode-session-id", "ses_test_generic_rule")

	if _, found := GetPreferredChannelByAffinity(ctx, "deepseek-v4.1-flash", "SVIP"); found {
		t.Fatal("首次请求不应命中绑定")
	}
	meta, ok := getChannelAffinityMeta(ctx)
	require.True(t, ok, "通用规则应命中并写入会话上下文")
	assert.Equal(t, "generic session trace", meta.RuleName)
	t.Cleanup(func() { _, _ = getChannelAffinityCache().DeleteMany([]string{meta.CacheKey}) })

	// 模拟重试换渠道成功后的迁移：绑定落到新渠道并沿用全局 TTL。
	require.True(t, MigrateChannelAffinity(ctx, 28))
	bound, found := GetPreferredChannelByAffinity(ctx, "deepseek-v4.1-flash", "SVIP")
	require.True(t, found)
	assert.Equal(t, 28, bound, "同一会话的后续请求直接命中迁移后的渠道")

	// 不同模型各自绑定，不会被同一会话键拽到同一渠道。
	other, _ := gin.CreateTestContext(httptest.NewRecorder())
	other.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	other.Request.Header.Set("x-opencode-session-id", "ses_test_generic_rule")
	if _, found := GetPreferredChannelByAffinity(other, "deepseek-v4.1-pro", "SVIP"); found {
		t.Fatal("不同模型应使用独立的会话键")
	}
}
