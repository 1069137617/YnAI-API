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
	"math"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

// cacheHitBucketSeconds 是缓存命中率的统计粒度：半小时。
const cacheHitBucketSeconds int64 = 1800

// cacheHitMaxHours 限制单次查询的窗口，避免一次扫太多日志。
const cacheHitMaxHours = 24 * 7

// cacheHitMinInputTokens 是纳入统计的最小输入 token 数。输入只有几十个 token
// 的请求，多命中 1 个 token 就能让命中率跳动几十个百分点，混进来只会让曲线
// 失去参考价值，所以这类小请求直接不计入。
const cacheHitMinInputTokens int64 = 10000

type CacheHitPoint struct {
	Ts          int64   `json:"ts"`
	HitRate     float64 `json:"hit_rate"`
	HitTokens   int64   `json:"hit_tokens"`
	InputTokens int64   `json:"input_tokens"`
	// Carried 为 true 表示这个半小时内没有请求，沿用上一个有数据的半小时。
	Carried bool `json:"carried"`
}

type CacheHitResult struct {
	ModelName     string          `json:"model_name"`
	BucketSeconds int64           `json:"bucket_seconds"`
	HasData       bool            `json:"has_data"`
	AvgHitRate    float64         `json:"avg_hit_rate"`
	HitTokens     int64           `json:"hit_tokens"`
	InputTokens   int64           `json:"input_tokens"`
	Series        []CacheHitPoint `json:"series"`
}

// CacheHitModelEntry 是模型广场批量拉取的单个模型缓存命中汇总。
type CacheHitModelEntry struct {
	ModelName   string  `json:"model_name"`
	HitRate     float64 `json:"hit_rate"`
	HitTokens   int64   `json:"hit_tokens"`
	InputTokens int64   `json:"input_tokens"`
}

// GetPerfCacheHitRates 一次返回所有模型的缓存命中率，供模型广场进页面即展示，
// 不必逐个点开；半小时走势仍走单模型的 /cache-hit。
func GetPerfCacheHitRates(c *gin.Context) {
	hours := parseCacheHitHours(c)
	now := time.Now().Unix()
	startTs := now - int64(hours)*3600
	rows, err := model.SumLogCacheHitByModel(startTs, now, cacheHitMinInputTokens)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"hours":  hours,
			"models": buildCacheHitModelEntries(rows),
		},
	})
}

// buildCacheHitModelEntries 把汇总行换算成命中率，按模型名排序保证输出稳定。
func buildCacheHitModelEntries(rows []model.CacheHitModelStat) []CacheHitModelEntry {
	entries := make([]CacheHitModelEntry, 0, len(rows))
	for _, row := range rows {
		if row.InputTokens <= 0 {
			continue
		}
		hit := row.HitTokens
		if hit < 0 {
			hit = 0
		}
		// 与单模型统计同口径：命中 token 超过输入时按输入封顶。
		if hit > row.InputTokens {
			hit = row.InputTokens
		}
		entries = append(entries, CacheHitModelEntry{
			ModelName:   row.ModelName,
			HitRate:     hitRate(hit, row.InputTokens),
			HitTokens:   hit,
			InputTokens: row.InputTokens,
		})
	}
	sort.Slice(entries, func(i int, j int) bool {
		return entries[i].ModelName < entries[j].ModelName
	})
	return entries
}

// parseCacheHitHours 解析查询窗口，超出范围或非法时回落到 24 小时。
func parseCacheHitHours(c *gin.Context) int {
	if rawHours := c.Query("hours"); rawHours != "" {
		if parsed, err := strconv.Atoi(rawHours); err == nil && parsed > 0 && parsed <= cacheHitMaxHours {
			return parsed
		}
	}
	return 24
}

// GetPerfCacheHitRate 返回模型按半小时统计的平均缓存命中率。
// 半小时内没有请求时沿用上一次统计；从未统计过则 has_data 为 false。
func GetPerfCacheHitRate(c *gin.Context) {
	modelName := c.Query("model")
	if modelName == "" {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("model is required"))
		return
	}

	hours := parseCacheHitHours(c)

	now := time.Now().Unix()
	startTs := now - int64(hours)*3600
	samples, err := model.GetLogCacheHitSamples(modelName, startTs, now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    buildCacheHitResult(modelName, samples, now),
	})
}

// buildCacheHitResult 把逐条日志样本压成半小时序列。
// 平均命中率按 token 加权，等于全部命中 token 除以全部输入 token；
// 输入少于 cacheHitMinInputTokens 的小请求不参与统计。
func buildCacheHitResult(modelName string, samples []model.CacheHitSample, endTs int64) CacheHitResult {
	type tokens struct {
		hit   int64
		input int64
	}

	buckets := make(map[int64]tokens, len(samples))
	for _, sample := range samples {
		if sample.InputTokens < cacheHitMinInputTokens {
			continue
		}
		hit := sample.ReadTokens
		if hit < 0 {
			hit = 0
		}
		// 上游偶尔把命中 token 报得比输入还大，按输入封顶，避免超过 100%。
		if hit > sample.InputTokens {
			hit = sample.InputTokens
		}
		bucketTs := sample.CreatedAt - sample.CreatedAt%cacheHitBucketSeconds
		value := buckets[bucketTs]
		value.hit += hit
		value.input += sample.InputTokens
		buckets[bucketTs] = value
	}

	result := CacheHitResult{
		ModelName:     modelName,
		BucketSeconds: cacheHitBucketSeconds,
		Series:        []CacheHitPoint{},
	}
	if len(buckets) == 0 {
		return result
	}

	var firstTs int64
	total := tokens{}
	for ts, value := range buckets {
		if firstTs == 0 || ts < firstTs {
			firstTs = ts
		}
		total.hit += value.hit
		total.input += value.input
	}
	result.HasData = true
	result.HitTokens = total.hit
	result.InputTokens = total.input
	result.AvgHitRate = hitRate(total.hit, total.input)

	// 从最早有数据的半小时一直铺到当前半小时，空档沿用上一次的有效值。
	current := tokens{}
	endBucket := endTs - endTs%cacheHitBucketSeconds
	for ts := firstTs; ts <= endBucket; ts += cacheHitBucketSeconds {
		value, ok := buckets[ts]
		carried := !ok
		if ok {
			current = value
		}
		result.Series = append(result.Series, CacheHitPoint{
			Ts:          ts,
			HitRate:     hitRate(current.hit, current.input),
			HitTokens:   current.hit,
			InputTokens: current.input,
			Carried:     carried,
		})
	}
	return result
}

func hitRate(hit int64, input int64) float64 {
	if input <= 0 {
		return 0
	}
	return math.Round(float64(hit)/float64(input)*10000) / 100
}
