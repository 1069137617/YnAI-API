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
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/model"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 样本正文按字节上限截断，且不能把一个汉字切成半个字节。
func TestTruncateChannelAnomalySampleKeepsRuneBoundary(t *testing.T) {
	assert.Empty(t, truncateChannelAnomalySample(""))

	fitted := strings.Repeat("a", channelAnomalySampleLimit)
	assert.Equal(t, fitted, truncateChannelAnomalySample(fitted))

	// 每个汉字 3 字节，2001 个汉字远超上限，截断后必须仍是合法 UTF-8 并以省略号结尾。
	truncated := truncateChannelAnomalySample(strings.Repeat("思", 2001))
	assert.True(t, utf8.ValidString(truncated))
	assert.True(t, strings.HasSuffix(truncated, "…"))
	assert.LessOrEqual(t, len(strings.TrimSuffix(truncated, "…")), channelAnomalySampleLimit)
}

// 同一天重复命中只累加计数，并用最近一次采集到的正文覆盖样本列。
func TestIncreaseChannelAnomalyKeepsLatestSample(t *testing.T) {
	previousDB := model.DB
	t.Cleanup(func() {
		model.DB = previousDB
	})

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	model.DB = db
	require.NoError(t, db.AutoMigrate(&model.ChannelAnomaly{}, &model.Channel{}))
	require.NoError(t, db.Create(&model.Channel{Id: 21, Name: "天巡", Key: "test-key"}).Error)

	day := int64(1_800_000_000)
	require.NoError(t, model.IncreaseChannelAnomaly(21, ChannelAnomalyThinkingLeak, "<thinking>第一次", day))
	require.NoError(t, model.IncreaseChannelAnomaly(21, ChannelAnomalyThinkingLeak, "", day+1))
	require.NoError(t, model.IncreaseChannelAnomaly(21, ChannelAnomalyThinkingLeak, "<thinking>第二次", day+2))

	stats, err := model.GetChannelAnomalyStatsSince("2000-01-01")
	require.NoError(t, err)
	require.Len(t, stats, 1)
	assert.Equal(t, int64(3), stats[0].Count)
	assert.Equal(t, "天巡", stats[0].ChannelName)
	assert.Equal(t, "<thinking>第二次", stats[0].SampleBody)
	assert.Equal(t, day+2, stats[0].SampleAt)
}

// 收尾补样本只覆盖样本列，计数与首次命中时间保持不变。
func TestUpdateChannelAnomalySampleKeepsCount(t *testing.T) {
	previousDB := model.DB
	t.Cleanup(func() {
		model.DB = previousDB
	})

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	model.DB = db
	require.NoError(t, db.AutoMigrate(&model.ChannelAnomaly{}, &model.Channel{}))
	require.NoError(t, db.Create(&model.Channel{Id: 31, Name: "DeepSeek（稳定）", Key: "test-key"}).Error)

	day := int64(1_800_000_000)
	require.NoError(t, model.IncreaseChannelAnomaly(31, ChannelAnomalyThinkingLeak, "<thinking>", day))
	require.NoError(t, model.UpdateChannelAnomalySample(31, ChannelAnomalyThinkingLeak, "<thinking>这次带完整正文</thinking>", day+60))

	stats, err := model.GetChannelAnomalyStatsSince("2000-01-01")
	require.NoError(t, err)
	require.Len(t, stats, 1)
	assert.Equal(t, int64(1), stats[0].Count)
	assert.Equal(t, "<thinking>这次带完整正文</thinking>", stats[0].SampleBody)
	assert.Equal(t, day+60, stats[0].SampleAt)

	var row model.ChannelAnomaly
	require.NoError(t, db.First(&row).Error)
	assert.Equal(t, day, row.FirstAt)
	assert.Equal(t, day, row.LastAt)
}
