package controller

import (
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/require"
)

func TestBuildCacheHitResultWithoutSamples(t *testing.T) {
	result := buildCacheHitResult("m", nil, 1800*10)

	require.False(t, result.HasData)
	require.Empty(t, result.Series)
	require.Zero(t, result.AvgHitRate)
}

func TestBuildCacheHitResultCarriesForwardIdleBuckets(t *testing.T) {
	base := int64(1800 * 1000)
	samples := []model.CacheHitSample{
		{CreatedAt: base + 10, ReadTokens: 100, InputTokens: 200},
		{CreatedAt: base + 2*1800 + 10, ReadTokens: 300, InputTokens: 300},
	}
	endTs := base + 3*1800 + 100

	result := buildCacheHitResult("m", samples, endTs)

	require.True(t, result.HasData)
	// 命中率按 token 加权：(100+300)/(200+300)
	require.InDelta(t, 80, result.AvgHitRate, 0.001)
	require.Equal(t, int64(400), result.HitTokens)
	require.Equal(t, int64(500), result.InputTokens)
	require.Len(t, result.Series, 4)

	require.False(t, result.Series[0].Carried)
	require.InDelta(t, 50, result.Series[0].HitRate, 0.001)

	// 中间空档沿用上一次统计
	require.True(t, result.Series[1].Carried)
	require.InDelta(t, 50, result.Series[1].HitRate, 0.001)
	require.Equal(t, int64(200), result.Series[1].InputTokens)

	require.False(t, result.Series[2].Carried)
	require.InDelta(t, 100, result.Series[2].HitRate, 0.001)

	// 窗口末尾的当前半小时同样沿用
	require.True(t, result.Series[3].Carried)
	require.InDelta(t, 100, result.Series[3].HitRate, 0.001)
}

func TestBuildCacheHitResultClampsHitAboveInput(t *testing.T) {
	base := int64(1800 * 1000)
	samples := []model.CacheHitSample{
		{CreatedAt: base + 1, ReadTokens: 900, InputTokens: 100},
	}

	result := buildCacheHitResult("m", samples, base+60)

	require.True(t, result.HasData)
	require.InDelta(t, 100, result.AvgHitRate, 0.001)
	require.Equal(t, int64(100), result.HitTokens)
}

func TestBuildCacheHitResultSkipsSamplesWithoutInput(t *testing.T) {
	base := int64(1800 * 1000)
	samples := []model.CacheHitSample{
		{CreatedAt: base + 1, ReadTokens: 50, InputTokens: 0},
	}

	result := buildCacheHitResult("m", samples, base+60)

	require.False(t, result.HasData)
}
