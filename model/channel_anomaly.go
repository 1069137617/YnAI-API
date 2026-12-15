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
package model

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ChannelAnomaly 按「渠道 × 异常类型 × 自然日」累计响应异常次数，供请求策略页
// 观察哪些渠道会返回格式有问题的响应（例如把思考写进正文）。只增不减，按自然日
// 分桶，查询最近若干天即可；新增判据时只要换一个 kind，不用改表结构。
type ChannelAnomaly struct {
	Id        int    `json:"id" gorm:"primaryKey;autoIncrement"`
	ChannelId int    `json:"channel_id" gorm:"uniqueIndex:idx_channel_anomaly,priority:1"`
	Kind      string `json:"kind" gorm:"type:varchar(32);uniqueIndex:idx_channel_anomaly,priority:2"`
	Day       string `json:"day" gorm:"type:varchar(10);uniqueIndex:idx_channel_anomaly,priority:3"`
	Count     int64  `json:"count"`
	FirstAt   int64  `json:"first_at"`
	LastAt    int64  `json:"last_at"`
	// SampleBody 最近一次命中该类异常时的响应正文片段（已截断），用于判断上游
	// 到底吐了什么；空字符串表示这次没采到正文（例如响应体太大或非文本）。
	SampleBody string `json:"sample_body" gorm:"type:text"`
	// SampleAt 采到 SampleBody 的时间戳
	SampleAt int64 `json:"sample_at"`
}

// ChannelAnomalyStat 是一个渠道某类异常在查询窗口内的聚合结果。
type ChannelAnomalyStat struct {
	ChannelId   int    `json:"channel_id"`
	ChannelName string `json:"channel_name"`
	Kind        string `json:"kind"`
	Count       int64  `json:"count"`
	LastAt      int64  `json:"last_at"`
	// SampleBody 最近一次采集到的响应正文片段，空表示没有样本
	SampleBody string `json:"sample_body"`
	// SampleAt 样本采集时间
	SampleAt int64 `json:"sample_at"`
}

// ChannelAnomalySample 保存每一次响应异常判定的正文样本（每次命中一行）。
// 与 ChannelAnomaly 聚合表分开：聚合表只留最近一次供卡片弹窗使用，本表保留
// 所有命中，供事后逐条核对上游到底返回了什么。
type ChannelAnomalySample struct {
	Id         int    `json:"id" gorm:"primaryKey;autoIncrement"`
	ChannelId  int    `json:"channel_id" gorm:"index"`
	Kind       string `json:"kind" gorm:"type:varchar(32)"`
	RequestId  string `json:"request_id" gorm:"type:varchar(64);index"`
	UserId     int    `json:"user_id"`
	ModelName  string `json:"model_name" gorm:"type:varchar(191)"`
	SampleBody string `json:"sample_body" gorm:"type:text"`
	CreatedAt  int64  `json:"created_at" gorm:"index"`
}

// InsertChannelAnomalySample 追加一条样本。每次异常都新增一行，不覆盖旧样本。
func InsertChannelAnomalySample(sample *ChannelAnomalySample) error {
	return DB.Create(sample).Error
}

// channelAnomalyDay 把时间戳换算成统计用的自然日（服务器本地时区）。
func channelAnomalyDay(ts int64) string {
	return time.Unix(ts, 0).Format("2006-01-02")
}

// IncreaseChannelAnomaly 给某渠道某类异常加一次计数。三库都用唯一索引做
// upsert：SQLite/PostgreSQL 走 ON CONFLICT，MySQL 走 ON DUPLICATE KEY UPDATE。
// sample 非空时连同时间戳一起覆盖到样本列，保留最近一次命中的正文片段。
func IncreaseChannelAnomaly(channelId int, kind string, sample string, now int64) error {
	row := ChannelAnomaly{
		ChannelId:  channelId,
		Kind:       kind,
		Day:        channelAnomalyDay(now),
		Count:      1,
		FirstAt:    now,
		LastAt:     now,
		SampleBody: sample,
		SampleAt:   now,
	}
	assignments := map[string]any{
		"count":   gorm.Expr("count + 1"),
		"last_at": now,
	}
	if sample != "" {
		assignments["sample_body"] = sample
		assignments["sample_at"] = now
	}
	return DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "channel_id"}, {Name: "kind"}, {Name: "day"}},
		DoUpdates: clause.Assignments(assignments),
	}).Create(&row).Error
}

// UpdateChannelAnomalySample 只覆盖某渠道某类异常当天的正文样本，不动计数。
// 流式响应要跨多帧累积样本，判定时先记一次计数，收尾时再用完整样本覆盖。
func UpdateChannelAnomalySample(channelId int, kind string, sample string, now int64) error {
	if sample == "" {
		return nil
	}
	return DB.Model(&ChannelAnomaly{}).
		Where("channel_id = ? AND kind = ? AND day = ?", channelId, kind, channelAnomalyDay(now)).
		Updates(map[string]any{
			"sample_body": sample,
			"sample_at":   now,
		}).Error
}

// GetChannelAnomalyStatsSince 读取 fromDay（含）之后按渠道与类型聚合的统计，
// 一并带出渠道名与最近一次采集到的正文样本，避免前端再查一次渠道列表。
func GetChannelAnomalyStatsSince(fromDay string) ([]ChannelAnomalyStat, error) {
	var stats []ChannelAnomalyStat
	err := DB.Table("channel_anomalies AS a").
		Select("a.channel_id AS channel_id, COALESCE(c.name, '') AS channel_name, a.kind AS kind, SUM(a.count) AS count, MAX(a.last_at) AS last_at").
		Joins("LEFT JOIN channels AS c ON c.id = a.channel_id").
		Where("a.day >= ?", fromDay).
		Group("a.channel_id, c.name, a.kind").
		Order("count DESC").
		Scan(&stats).Error
	if err != nil {
		return nil, err
	}
	// 样本列不参与聚合（聚合后拿不到对应行），单独取一遍再按渠道+类型合并；
	// 同一天有多行时保留 sample_at 最新的那条。
	var samples []ChannelAnomaly
	if err := DB.Table("channel_anomalies").
		Select("channel_id, kind, sample_body, sample_at").
		Where("day >= ? AND sample_body <> ?", fromDay, "").
		Find(&samples).Error; err != nil {
		return nil, err
	}
	type statKey struct {
		channelId int
		kind      string
	}
	latest := make(map[statKey]ChannelAnomaly, len(samples))
	for _, sample := range samples {
		key := statKey{channelId: sample.ChannelId, kind: sample.Kind}
		if kept, ok := latest[key]; ok && kept.SampleAt >= sample.SampleAt {
			continue
		}
		latest[key] = sample
	}
	for i := range stats {
		if sample, ok := latest[statKey{channelId: stats[i].ChannelId, kind: stats[i].Kind}]; ok {
			stats[i].SampleBody = sample.SampleBody
			stats[i].SampleAt = sample.SampleAt
		}
	}
	return stats, nil
}
