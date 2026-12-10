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
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/require"
)

// 模型广场的批量汇总：按模型名排序、输入为空的行丢弃、命中超出输入按输入封顶。
func TestBuildCacheHitModelEntries(t *testing.T) {
	entries := buildCacheHitModelEntries([]model.CacheHitModelStat{
		{ModelName: "zeta", HitTokens: 5000, InputTokens: 20000},
		{ModelName: "alpha", HitTokens: 30000, InputTokens: 20000},
		{ModelName: "no-input", HitTokens: 100, InputTokens: 0},
	})

	require.Len(t, entries, 2)
	require.Equal(t, "alpha", entries[0].ModelName)
	require.InDelta(t, 100, entries[0].HitRate, 0.001)
	require.Equal(t, int64(20000), entries[0].HitTokens)
	require.Equal(t, "zeta", entries[1].ModelName)
	require.InDelta(t, 25, entries[1].HitRate, 0.001)
	require.Equal(t, int64(5000), entries[1].HitTokens)
	require.Equal(t, int64(20000), entries[1].InputTokens)
}

func TestBuildCacheHitResultWithoutSamples(t *testing.T) {
	result := buildCacheHitResult("m", nil, 1800*10)

	require.False(t, result.HasData)
	require.Empty(t, result.Series)
	require.Zero(t, result.AvgHitRate)
}

func TestBuildCacheHitResultCarriesForwardIdleBuckets(t *testing.T) {
	base := int64(1800 * 1000)
	samples := []model.CacheHitSample{
		{CreatedAt: base + 10, ReadTokens: 5000, InputTokens: 10000},
		{CreatedAt: base + 2*1800 + 10, ReadTokens: 30000, InputTokens: 30000},
	}
	endTs := base + 3*1800 + 100

	result := buildCacheHitResult("m", samples, endTs)

	require.True(t, result.HasData)
	// 命中率按 token 加权：(5000+30000)/(10000+30000)
	require.InDelta(t, 87.5, result.AvgHitRate, 0.001)
	require.Equal(t, int64(35000), result.HitTokens)
	require.Equal(t, int64(40000), result.InputTokens)
	require.Len(t, result.Series, 4)

	require.False(t, result.Series[0].Carried)
	require.InDelta(t, 50, result.Series[0].HitRate, 0.001)

	// 中间空档沿用上一次统计
	require.True(t, result.Series[1].Carried)
	require.InDelta(t, 50, result.Series[1].HitRate, 0.001)
	require.Equal(t, int64(10000), result.Series[1].InputTokens)

	require.False(t, result.Series[2].Carried)
	require.InDelta(t, 100, result.Series[2].HitRate, 0.001)

	// 窗口末尾的当前半小时同样沿用
	require.True(t, result.Series[3].Carried)
	require.InDelta(t, 100, result.Series[3].HitRate, 0.001)
}

func TestBuildCacheHitResultClampsHitAboveInput(t *testing.T) {
	base := int64(1800 * 1000)
	samples := []model.CacheHitSample{
		{CreatedAt: base + 1, ReadTokens: 20000, InputTokens: 10000},
	}

	result := buildCacheHitResult("m", samples, base+60)

	require.True(t, result.HasData)
	require.InDelta(t, 100, result.AvgHitRate, 0.001)
	require.Equal(t, int64(10000), result.HitTokens)
}

// 输入不足 1 万 token 的小请求不参与统计：它们只要命中几个 token 就能把
// 命中率拉高或拉低几十个百分点。
func TestBuildCacheHitResultSkipsSmallRequests(t *testing.T) {
	base := int64(1800 * 1000)
	samples := []model.CacheHitSample{
		{CreatedAt: base + 1, ReadTokens: 50, InputTokens: 0},
		{CreatedAt: base + 2, ReadTokens: 3000, InputTokens: 9999},
	}

	result := buildCacheHitResult("m", samples, base+60)

	require.False(t, result.HasData)
	require.Zero(t, result.InputTokens)

	// 正好 1 万 token 的请求计入，且小请求的命中 token 不混进来。
	samples = append(samples, model.CacheHitSample{
		CreatedAt: base + 3, ReadTokens: 4000, InputTokens: 10000,
	})
	result = buildCacheHitResult("m", samples, base+60)

	require.True(t, result.HasData)
	require.Equal(t, int64(4000), result.HitTokens)
	require.Equal(t, int64(10000), result.InputTokens)
	require.InDelta(t, 40, result.AvgHitRate, 0.001)
}
