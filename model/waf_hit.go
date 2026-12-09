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
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/waf"
	"github.com/QuantumNous/new-api/setting/waf_setting"
	"gorm.io/gorm"
)

const (
	wafHitQueueSize  = 4096
	wafHitBatchSize  = 200
	wafHitMaxPerPage = 100
)

// WAFHit 是一次 WAF 命中的落库记录。Authorization、API Key 等凭据绝不进入
// 这张表；query 与正文片段在写入前由中间件打码并截断。
type WAFHit struct {
	Id        int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	CreatedAt int64  `json:"created_at" gorm:"type:bigint;index"`
	Ip        string `json:"ip" gorm:"type:varchar(64);index"`
	Method    string `json:"method" gorm:"type:varchar(16)"`
	Path      string `json:"path" gorm:"type:varchar(512)"`
	Query     string `json:"query" gorm:"type:text"`
	Body      string `json:"body" gorm:"type:text"`
	// BodyFile 是被拦截控制面请求的完整正文文件名（相对日志目录下的
	// waf-bodies），Body 字段仍是打码后的前 2KB 片段。
	BodyFile      string `json:"body_file" gorm:"type:varchar(191);not null;default:''"`
	BodyBytes     int    `json:"body_bytes" gorm:"not null;default:0"`
	BodyTruncated bool   `json:"body_truncated" gorm:"not null;default:false"`
	RuleId        string `json:"rule_id" gorm:"type:varchar(64);index"`
	RuleName      string `json:"rule_name" gorm:"type:varchar(128)"`
	Category      string `json:"category" gorm:"type:varchar(32)"`
	Action        string `json:"action" gorm:"type:varchar(16);index"`
	Severity      string `json:"severity" gorm:"type:varchar(16)"`
	// Status 是这次请求真实返回给客户端的状态码：仅记录模式下请求照常放行，
	// 因此它是业务处理后的真实响应码；拦截模式下等于 WafStatus。
	Status int `json:"status"`
	// WafStatus 是规则命中时 WAF 本应返回的状态码（block 403 / CC 429），
	// 仅记录模式下用它说明「如果开启拦截会是什么结果」。
	WafStatus int    `json:"waf_status"`
	UserAgent string `json:"user_agent" gorm:"type:varchar(512)"`
	RequestId string `json:"request_id" gorm:"type:varchar(64)"`
	Matched   string `json:"matched" gorm:"type:varchar(255)"`
	Host      string `json:"host" gorm:"type:varchar(255)"`
}

// WAFHitFilter 是拦截记录列表的查询条件。
type WAFHitFilter struct {
	Page     int
	PageSize int
	RuleId   string
	Action   string
	Ip       string
	Path     string
	Start    int64
	End      int64
}

// WAFRuleStat 是按规则聚合的命中数。
type WAFRuleStat struct {
	RuleId    string `json:"rule_id"`
	Blocked   int64  `json:"blocked"`
	Monitored int64  `json:"monitored"`
}

// WAFIPStat 是命中次数最多的来源 IP。
type WAFIPStat struct {
	Ip    string `json:"ip"`
	Count int64  `json:"count"`
}

// WAFHitStats 是页面顶部的统计汇总。
type WAFHitStats struct {
	Blocked   int64         `json:"blocked"`
	Monitored int64         `json:"monitored"`
	Total     int64         `json:"total"`
	ByRule    []WAFRuleStat `json:"by_rule"`
	TopIPs    []WAFIPStat   `json:"top_ips"`
}

var (
	wafHitQueue      = make(chan WAFHit, wafHitQueueSize)
	wafHitWriterOnce sync.Once
	wafHitDropped    atomic.Uint64
)

// StartWAFHitWriter 启动异步批量写入器和保留期清理。只启动一次；写入失败
// 只丢这一批记录，不影响业务请求。
func StartWAFHitWriter() {
	wafHitWriterOnce.Do(func() {
		go wafHitWriterLoop()
	})
}

// EnqueueWAFHit 把命中记录放入内存队列。队列满时直接丢弃，避免攻击流量
// 把数据库写放大。
func EnqueueWAFHit(hit WAFHit) {
	if hit.CreatedAt == 0 {
		hit.CreatedAt = time.Now().Unix()
	}
	select {
	case wafHitQueue <- hit:
	default:
		// 队列满只丢本条，但必须留下痕迹：丢了多少、从什么时候开始，
		// 是事后判断「记录不全」的唯一线索。
		if dropped := wafHitDropped.Add(1); dropped%500 == 1 {
			common.SysError(common.LogText("WAF hit queue is full; %d records dropped so far", dropped))
		}
	}
}

// WAFHitDropped 返回启动以来因队列满丢弃的记录数，供排障使用。
func WAFHitDropped() uint64 {
	return wafHitDropped.Load()
}

func wafHitWriterLoop() {
	batch := make([]WAFHit, 0, wafHitBatchSize)
	flushTicker := time.NewTicker(time.Second)
	defer flushTicker.Stop()
	retentionTicker := time.NewTicker(6 * time.Hour)
	defer retentionTicker.Stop()

	flush := func() {
		if len(batch) == 0 {
			return
		}
		if DB != nil {
			if err := DB.CreateInBatches(batch, wafHitBatchSize).Error; err != nil {
				common.SysError(common.LogText("failed to persist WAF hits: %s", err.Error()))
			}
		}
		batch = batch[:0]
	}

	for {
		select {
		case hit := <-wafHitQueue:
			batch = append(batch, hit)
			if len(batch) >= wafHitBatchSize {
				flush()
			}
		case <-flushTicker.C:
			flush()
		case <-retentionTicker.C:
			CleanupWAFHits()
		}
	}
}

// CleanupWAFHits 删除超过保留期和超过条数上限的记录。多节点部署时只由
// master 节点执行，避免重复删除。
func CleanupWAFHits() {
	if DB == nil || !common.IsMasterNode {
		return
	}
	setting := waf_setting.GetWAFSetting()
	retentionDays := setting.RetentionDays
	if retentionDays < 1 {
		retentionDays = 1
	}
	cutoff := time.Now().AddDate(0, 0, -retentionDays).Unix()
	if err := DB.Where("created_at < ?", cutoff).Delete(&WAFHit{}).Error; err != nil {
		common.SysError(common.LogText("failed to clean expired WAF hits: %s", err.Error()))
		return
	}
	// 正文文件按自己的保留期与容量上限清理，和记录条数分开计算。
	waf.PruneCapturedBodies(waf.CurrentCaptureConfig())
	maxRecords := setting.MaxRecords
	if maxRecords < 1000 {
		maxRecords = 1000
	}
	var total int64
	if err := DB.Model(&WAFHit{}).Count(&total).Error; err != nil {
		return
	}
	excess := total - int64(maxRecords)
	if excess <= 0 {
		return
	}
	if excess > 10000 {
		excess = 10000
	}
	var ids []int64
	if err := DB.Model(&WAFHit{}).Order("id ASC").Limit(int(excess)).Pluck("id", &ids).Error; err != nil || len(ids) == 0 {
		return
	}
	if err := DB.Where("id IN ?", ids).Delete(&WAFHit{}).Error; err != nil {
		common.SysError(common.LogText("failed to trim WAF hits: %s", err.Error()))
	}
}

// ListWAFHits 返回分页后的拦截记录和总数。
func ListWAFHits(filter WAFHitFilter) ([]WAFHit, int64, error) {
	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > wafHitMaxPerPage {
		pageSize = wafHitMaxPerPage
	}
	query := DB.Model(&WAFHit{})
	if filter.RuleId != "" {
		query = query.Where("rule_id = ?", filter.RuleId)
	}
	if filter.Action != "" {
		query = query.Where("action = ?", filter.Action)
	}
	if filter.Ip != "" {
		query = query.Where("ip LIKE ?", "%"+filter.Ip+"%")
	}
	if filter.Path != "" {
		query = query.Where("path LIKE ?", "%"+filter.Path+"%")
	}
	if filter.Start > 0 {
		query = query.Where("created_at >= ?", filter.Start)
	}
	if filter.End > 0 {
		query = query.Where("created_at <= ?", filter.End)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	hits := make([]WAFHit, 0, pageSize)
	err := query.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&hits).Error
	return hits, total, err
}

// GetWAFHitStats 汇总自 since 以来的命中数，并按规则和来源 IP 聚合。
func GetWAFHitStats(since int64) (WAFHitStats, error) {
	stats := WAFHitStats{ByRule: []WAFRuleStat{}, TopIPs: []WAFIPStat{}}
	blockedCounts := make([]struct {
		RuleId string
		Total  int64
	}, 0)
	if err := DB.Model(&WAFHit{}).
		Select("rule_id, COUNT(*) AS total").
		Where("created_at >= ? AND action = ?", since, "block").
		Group("rule_id").
		Scan(&blockedCounts).Error; err != nil {
		return stats, err
	}
	monitoredCounts := make([]struct {
		RuleId string
		Total  int64
	}, 0)
	if err := DB.Model(&WAFHit{}).
		Select("rule_id, COUNT(*) AS total").
		Where("created_at >= ? AND action = ?", since, "monitor").
		Group("rule_id").
		Scan(&monitoredCounts).Error; err != nil {
		return stats, err
	}
	byRule := make(map[string]*WAFRuleStat)
	for _, row := range blockedCounts {
		item := byRule[row.RuleId]
		if item == nil {
			item = &WAFRuleStat{RuleId: row.RuleId}
			byRule[row.RuleId] = item
		}
		item.Blocked = row.Total
		stats.Blocked += row.Total
	}
	for _, row := range monitoredCounts {
		item := byRule[row.RuleId]
		if item == nil {
			item = &WAFRuleStat{RuleId: row.RuleId}
			byRule[row.RuleId] = item
		}
		item.Monitored = row.Total
		stats.Monitored += row.Total
	}
	stats.Total = stats.Blocked + stats.Monitored
	for _, item := range byRule {
		stats.ByRule = append(stats.ByRule, *item)
	}
	slices.SortFunc(stats.ByRule, func(a, b WAFRuleStat) int {
		return int((b.Blocked + b.Monitored) - (a.Blocked + a.Monitored))
	})
	topIPs := make([]struct {
		Ip    string
		Total int64
	}, 0)
	if err := DB.Model(&WAFHit{}).
		Select("ip, COUNT(*) AS total").
		Where("created_at >= ?", since).
		Group("ip").
		Order("total DESC").
		Limit(5).
		Scan(&topIPs).Error; err != nil {
		return stats, err
	}
	for _, row := range topIPs {
		stats.TopIPs = append(stats.TopIPs, WAFIPStat{Ip: row.Ip, Count: row.Total})
	}
	return stats, nil
}

// WAFHitStorage 返回记录总量与最早一条的时间戳，用于页面展示存储占用。
func WAFHitStorage() (int64, int64) {
	var total int64
	if err := DB.Model(&WAFHit{}).Count(&total).Error; err != nil || total == 0 {
		return 0, 0
	}
	var oldest int64
	if err := DB.Model(&WAFHit{}).Select("COALESCE(MIN(created_at), 0)").Scan(&oldest).Error; err != nil {
		return total, 0
	}
	return total, oldest
}

// DeleteAllWAFHits 清空拦截记录与它们的正文文件，返回删除条数。
func DeleteAllWAFHits() (int64, error) {
	var total int64
	if err := DB.Model(&WAFHit{}).Count(&total).Error; err != nil {
		return 0, err
	}
	if total == 0 {
		return 0, nil
	}
	err := DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Where("1 = 1").Delete(&WAFHit{}).Error
	if err == nil {
		waf.ClearCapturedBodies()
	}
	return total, err
}

// GetWAFHit 按 id 取单条记录，用于正文文件下载。
func GetWAFHit(id int64) (*WAFHit, error) {
	var hit WAFHit
	if err := DB.Where("id = ?", id).First(&hit).Error; err != nil {
		return nil, err
	}
	return &hit, nil
}
