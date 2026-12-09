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
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/waf"
	"github.com/QuantumNous/new-api/setting/waf_setting"
	"github.com/gin-gonic/gin"
)

const (
	wafOptionPrefix = "waf."

	wafOverviewStatsHours = 24
	wafMaxPathListEntries = 500
	wafMaxPathLength      = 512
)

// wafRuleToggles 是接口层的规则开关，字段名与前端页面一一对应。
type wafRuleToggles struct {
	SQLInjection     bool `json:"sql_injection"`
	XSS              bool `json:"xss"`
	PathTraversal    bool `json:"path_traversal"`
	CommandInjection bool `json:"command_injection"`
	ScannerUserAgent bool `json:"scanner_ua"`
	ProbePath        bool `json:"probe_path"`
	RateLimit        bool `json:"rate_limit"`
	ConcurrencyLimit bool `json:"concurrency_limit"`
	IPBlacklist      bool `json:"ip_blacklist"`
}

type wafRateLimitConfig struct {
	Enabled       bool `json:"enabled"`
	Count         int  `json:"count"`
	WindowSeconds int  `json:"window_seconds"`
}

type wafConcurrencyConfig struct {
	Enabled bool `json:"enabled"`
	Count   int  `json:"count"`
}

// wafAutoBanConfig 是攻击次数封禁配置：窗口内命中阈值次即封禁该 IP。
type wafAutoBanConfig struct {
	Enabled         bool `json:"enabled"`
	Threshold       int  `json:"threshold"`
	WindowSeconds   int  `json:"window_seconds"`
	DurationSeconds int  `json:"duration_seconds"`
	// CcDurationSeconds 是 CC 命中触发的封禁时长，0 表示 CC 只计数不封禁。
	CcDurationSeconds int `json:"cc_duration_seconds"`
}

// wafCaptureConfig 是拦截正文采集配置：把被拦下的控制面请求正文完整落盘。
type wafCaptureConfig struct {
	Enabled       bool `json:"enabled"`
	MaxKB         int  `json:"max_kb"`
	MaxTotalMB    int  `json:"max_total_mb"`
	RetentionDays int  `json:"retention_days"`
}

// wafSettingsRequest 是全量替换式的保存请求；前端每次都提交完整配置。
type wafSettingsRequest struct {
	Enabled          bool                 `json:"enabled"`
	Mode             string               `json:"mode"`
	Rules            wafRuleToggles       `json:"rules"`
	IPBlacklist      []string             `json:"ip_blacklist"`
	IPWhitelist      []string             `json:"ip_whitelist"`
	ExcludePaths     []string             `json:"exclude_paths"`
	BodyExcludePaths []string             `json:"body_exclude_paths"`
	InspectBody      bool                 `json:"inspect_body"`
	BodyLimitKB      int                  `json:"body_limit_kb"`
	CaptureBody      wafCaptureConfig     `json:"capture_body"`
	RateLimit        wafRateLimitConfig   `json:"rate_limit"`
	ConcurrencyLimit wafConcurrencyConfig `json:"concurrency_limit"`
	AutoBan          wafAutoBanConfig     `json:"auto_ban"`
	CustomRules      []waf.CustomRule     `json:"custom_rules"`
	RetentionDays    int                  `json:"retention_days"`
	MaxRecords       int                  `json:"max_records"`
}

type wafStorageStats struct {
	RecordsTotal    int64 `json:"records_total"`
	OldestCreatedAt int64 `json:"oldest_created_at"`
	// Dropped 是进程启动以来因写入队列满被丢弃的记录数，为 0 时说明没有丢。
	Dropped uint64 `json:"dropped"`
}

type wafStatsResponse struct {
	WindowHours int `json:"window_hours"`
	model.WAFHitStats
}

// wafOverviewResponse 是页面首屏需要的全部配置与统计。
type wafOverviewResponse struct {
	Enabled          bool                 `json:"enabled"`
	Mode             string               `json:"mode"`
	ClientIp         string               `json:"client_ip"`
	Rules            wafRuleToggles       `json:"rules"`
	IPBlacklist      []string             `json:"ip_blacklist"`
	IPWhitelist      []string             `json:"ip_whitelist"`
	ExcludePaths     []string             `json:"exclude_paths"`
	BodyExcludePaths []string             `json:"body_exclude_paths"`
	InspectBody      bool                 `json:"inspect_body"`
	BodyLimitKB      int                  `json:"body_limit_kb"`
	CaptureBody      wafCaptureConfig     `json:"capture_body"`
	RateLimit        wafRateLimitConfig   `json:"rate_limit"`
	ConcurrencyLimit wafConcurrencyConfig `json:"concurrency_limit"`
	AutoBan          wafAutoBanConfig     `json:"auto_ban"`
	CustomRules      []waf.CustomRule     `json:"custom_rules"`
	RetentionDays    int                  `json:"retention_days"`
	MaxRecords       int                  `json:"max_records"`
	Stats            wafStatsResponse     `json:"stats"`
	Storage          wafStorageStats      `json:"storage"`
}

// GetWAFOverview 返回 WAF 配置、当前识别到的客户端 IP 与最近 24 小时统计。
func GetWAFOverview(c *gin.Context) {
	setting := waf_setting.GetWAFSetting()
	stats, err := model.GetWAFHitStats(time.Now().Add(-wafOverviewStatsHours * time.Hour).Unix())
	if err != nil {
		common.SysError(common.LogText("failed to load WAF stats: %s", err.Error()))
	}
	total, oldest := model.WAFHitStorage()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    buildWAFOverview(c, setting, stats, total, oldest),
	})
}

// UpdateWAFSettings 校验并保存完整配置。所有键走 UpdateOptionsBulk 一次提交，
// 避免部分规则生效、部分失败的中间状态。
func UpdateWAFSettings(c *gin.Context) {
	var request wafSettingsRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid request body: " + err.Error()})
		return
	}
	values, err := buildWAFOptionValues(request)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	if err := model.UpdateOptionsBulk(values); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	GetWAFOverview(c)
}

// ListWAFRecords 分页返回拦截记录，支持按规则、处置、IP、路径和时间筛选。
func ListWAFRecords(c *gin.Context) {
	page, err := parseIntQuery(c, "page", 1)
	if err != nil || page < 1 {
		page = 1
	}
	pageSize, err := parseIntQuery(c, "page_size", 20)
	if err != nil || pageSize < 1 {
		pageSize = 20
	}
	action := strings.TrimSpace(c.Query("action"))
	if action != "" && action != waf.ActionBlock && action != waf.ActionMonitor {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid action filter"})
		return
	}
	filter := model.WAFHitFilter{
		Page:     page,
		PageSize: pageSize,
		RuleId:   strings.TrimSpace(c.Query("rule")),
		Action:   action,
		Ip:       strings.TrimSpace(c.Query("ip")),
		Path:     strings.TrimSpace(c.Query("path")),
	}
	if filter.Start, err = parseInt64Query(c, "start"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid start timestamp"})
		return
	}
	if filter.End, err = parseInt64Query(c, "end"); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid end timestamp"})
		return
	}
	items, total, err := model.ListWAFHits(filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "failed to query WAF records"})
		return
	}
	if items == nil {
		items = []model.WAFHit{}
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"items":     items,
			"total":     total,
			"page":      filter.Page,
			"page_size": min(filter.PageSize, 100),
		},
	})
}

// GetWAFStats 返回指定时间窗内的命中统计，供页面刷新指标。
func GetWAFStats(c *gin.Context) {
	hours, err := parseIntQuery(c, "hours", wafOverviewStatsHours)
	if err != nil || hours < 1 {
		hours = wafOverviewStatsHours
	}
	if hours > 720 {
		hours = 720
	}
	stats, err := model.GetWAFHitStats(time.Now().Add(-time.Duration(hours) * time.Hour).Unix())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "failed to query WAF stats"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": wafStatsResponse{WindowHours: hours, WAFHitStats: stats}})
}

// ListWAFBans 返回当前生效的自动封禁。封禁状态只在内存里，进程重启即清空。
func ListWAFBans(c *gin.Context) {
	items := waf.Current().Bans(time.Now())
	if items == nil {
		items = []waf.Ban{}
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"items": items,
			"total": len(items),
		},
	})
}

// UnbanWAFIP 手动解除单个 IP 的封禁，data.removed 表示该 IP 之前是否在封禁名单里。
func UnbanWAFIP(c *gin.Context) {
	ip := strings.TrimSpace(c.Param("ip"))
	if ip == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "ip is required"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    gin.H{"removed": waf.Current().Unban(ip)},
	})
}

// ClearWAFBans 清空封禁名单与攻击计数，返回清掉的封禁条数。
func ClearWAFBans(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    gin.H{"removed": waf.Current().ClearBans()},
	})
}

// ClearWAFRecords 清空全部拦截记录，返回删除条数。
func ClearWAFRecords(c *gin.Context) {
	deleted, err := model.DeleteAllWAFHits()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "failed to clear WAF records"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"deleted": deleted}})
}

// GetWAFRecordBody 返回一条拦截记录对应的完整正文文件。只有被拦截的控制面
// 请求才会采集，没有采集的记录返回 404；download=1 时按附件下发。
func GetWAFRecordBody(c *gin.Context) {
	id, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid record id"})
		return
	}
	record, err := model.GetWAFHit(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "record not found"})
		return
	}
	if record.BodyFile == "" {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "request body was not captured"})
		return
	}
	data, err := waf.ReadCapturedBody(record.BodyFile)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "captured body file is missing"})
		return
	}
	disposition := "inline"
	if strings.TrimSpace(c.Query("download")) == "1" {
		disposition = "attachment"
	}
	c.Header("Content-Disposition", disposition+`; filename="waf-body-`+strconv.FormatInt(id, 10)+`.body"`)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "text/plain; charset=utf-8", data)
}

func buildWAFOverview(c *gin.Context, setting waf_setting.WAFSetting, stats model.WAFHitStats, total, oldest int64) wafOverviewResponse {
	rules := wafRuleToggles{
		SQLInjection:     setting.RuleSQLInjection,
		XSS:              setting.RuleXSS,
		PathTraversal:    setting.RulePathTraversal,
		CommandInjection: setting.RuleCommandInjection,
		ScannerUserAgent: setting.RuleScannerUserAgent,
		ProbePath:        setting.RuleProbePath,
		RateLimit:        setting.RuleRateLimit,
		ConcurrencyLimit: setting.RuleConcurrencyLimit,
		IPBlacklist:      setting.RuleIPBlacklist,
	}
	customRules := make([]waf.CustomRule, 0)
	if strings.TrimSpace(setting.CustomRules) != "" {
		_ = common.Unmarshal([]byte(setting.CustomRules), &customRules)
	}
	if customRules == nil {
		customRules = []waf.CustomRule{}
	}
	return wafOverviewResponse{
		Enabled:          setting.Enabled,
		Mode:             setting.Mode,
		ClientIp:         waf.ResolveClientIP(c.Request.RemoteAddr, c.Request.Header.Get("X-Real-IP"), c.ClientIP()),
		Rules:            rules,
		IPBlacklist:      splitWAFList(setting.IPBlacklist),
		IPWhitelist:      splitWAFList(setting.IPWhitelist),
		ExcludePaths:     splitWAFList(setting.ExcludePaths),
		BodyExcludePaths: splitWAFList(setting.BodyExcludePaths),
		InspectBody:      setting.InspectBody,
		BodyLimitKB:      setting.BodyLimitKB,
		CaptureBody: wafCaptureConfig{
			Enabled:       setting.CaptureBodyEnabled,
			MaxKB:         setting.CaptureBodyMaxKB,
			MaxTotalMB:    setting.CaptureBodyMaxTotalMB,
			RetentionDays: setting.CaptureBodyRetentionDays,
		},
		RateLimit:        wafRateLimitConfig{Enabled: setting.RuleRateLimit, Count: setting.RateLimitCount, WindowSeconds: setting.RateLimitWindowSeconds},
		ConcurrencyLimit: wafConcurrencyConfig{Enabled: setting.RuleConcurrencyLimit, Count: setting.ConcurrencyLimit},
		AutoBan: wafAutoBanConfig{
			Enabled:           setting.AutoBanEnabled,
			Threshold:         setting.AutoBanThreshold,
			WindowSeconds:     setting.AutoBanWindowSeconds,
			DurationSeconds:   setting.AutoBanDurationSeconds,
			CcDurationSeconds: setting.AutoBanCCDurationSeconds,
		},
		CustomRules:   customRules,
		RetentionDays: setting.RetentionDays,
		MaxRecords:    setting.MaxRecords,
		Stats:         wafStatsResponse{WindowHours: wafOverviewStatsHours, WAFHitStats: stats},
		Storage: wafStorageStats{
			RecordsTotal:    total,
			OldestCreatedAt: oldest,
			Dropped:         model.WAFHitDropped(),
		},
	}
}

func buildWAFOptionValues(request wafSettingsRequest) (map[string]string, error) {
	if request.Mode != waf_setting.ModeMonitor && request.Mode != waf_setting.ModeBlock {
		return nil, errWAF("mode must be monitor or block")
	}
	ipBlacklist, err := waf.ValidateIPList(request.IPBlacklist)
	if err != nil {
		return nil, errWAF("ip deny list: " + err.Error())
	}
	ipWhitelist, err := waf.ValidateIPList(request.IPWhitelist)
	if err != nil {
		return nil, errWAF("ip allow list: " + err.Error())
	}
	excludePaths, err := validateWAFPaths(request.ExcludePaths)
	if err != nil {
		return nil, errWAF("excluded paths: " + err.Error())
	}
	bodyExcludePaths, err := validateWAFPaths(request.BodyExcludePaths)
	if err != nil {
		return nil, errWAF("body inspection exclusions: " + err.Error())
	}
	if request.BodyLimitKB < 1 || request.BodyLimitKB > 1024 {
		return nil, errWAF("body scan limit must be between 1 and 1024 KB")
	}
	if request.CaptureBody.MaxKB < 1 || request.CaptureBody.MaxKB > 64*1024 {
		return nil, errWAF("captured body limit must be between 1 and 65536 KB")
	}
	if request.CaptureBody.MaxTotalMB < 64 || request.CaptureBody.MaxTotalMB > 100*1024 {
		return nil, errWAF("captured body storage limit must be between 64 and 102400 MB")
	}
	if request.CaptureBody.RetentionDays < 1 || request.CaptureBody.RetentionDays > 90 {
		return nil, errWAF("captured body retention must be between 1 and 90 days")
	}
	if request.RateLimit.Count < 1 || request.RateLimit.Count > 100000 {
		return nil, errWAF("rate limit count must be between 1 and 100000")
	}
	if request.RateLimit.WindowSeconds < 10 || request.RateLimit.WindowSeconds > 3600 {
		return nil, errWAF("rate limit window must be between 10 and 3600 seconds")
	}
	if request.ConcurrencyLimit.Count < 1 || request.ConcurrencyLimit.Count > 1024 {
		return nil, errWAF("concurrency limit must be between 1 and 1024")
	}
	if request.AutoBan.Threshold < 1 || request.AutoBan.Threshold > 10000 {
		return nil, errWAF("auto ban threshold must be between 1 and 10000")
	}
	if request.AutoBan.WindowSeconds < 10 || request.AutoBan.WindowSeconds > 86400 {
		return nil, errWAF("auto ban window must be between 10 and 86400 seconds")
	}
	if request.AutoBan.DurationSeconds < 60 || request.AutoBan.DurationSeconds > 604800 {
		return nil, errWAF("auto ban duration must be between 60 and 604800 seconds")
	}
	// 0 表示 CC 命中只计数不封禁，其余取值与攻击规则的时长同区间。
	if request.AutoBan.CcDurationSeconds != 0 &&
		(request.AutoBan.CcDurationSeconds < 60 || request.AutoBan.CcDurationSeconds > 604800) {
		return nil, errWAF("CC ban duration must be 0 or between 60 and 604800 seconds")
	}
	if request.RetentionDays < 1 || request.RetentionDays > 90 {
		return nil, errWAF("record retention must be between 1 and 90 days")
	}
	if request.MaxRecords < 1000 || request.MaxRecords > 1000000 {
		return nil, errWAF("maximum stored records must be between 1000 and 1000000")
	}
	customRules := waf.NormalizeCustomRules(request.CustomRules)
	if err := waf.ValidateCustomRules(customRules); err != nil {
		return nil, errWAF("custom rules: " + err.Error())
	}
	customRulesJSON, err := common.Marshal(customRules)
	if err != nil {
		return nil, errWAF("custom rules: " + err.Error())
	}
	// rules.rate_limit / rules.concurrency_limit 是权威开关，嵌套的 enabled
	// 只做兼容性 OR。
	ruleRateLimit := request.Rules.RateLimit || request.RateLimit.Enabled
	ruleConcurrencyLimit := request.Rules.ConcurrencyLimit || request.ConcurrencyLimit.Enabled
	values := map[string]string{
		wafOptionPrefix + "enabled":                      strconv.FormatBool(request.Enabled),
		wafOptionPrefix + "mode":                         request.Mode,
		wafOptionPrefix + "rule_sql_injection":           strconv.FormatBool(request.Rules.SQLInjection),
		wafOptionPrefix + "rule_xss":                     strconv.FormatBool(request.Rules.XSS),
		wafOptionPrefix + "rule_path_traversal":          strconv.FormatBool(request.Rules.PathTraversal),
		wafOptionPrefix + "rule_command_injection":       strconv.FormatBool(request.Rules.CommandInjection),
		wafOptionPrefix + "rule_scanner_ua":              strconv.FormatBool(request.Rules.ScannerUserAgent),
		wafOptionPrefix + "rule_probe_path":              strconv.FormatBool(request.Rules.ProbePath),
		wafOptionPrefix + "rule_rate_limit":              strconv.FormatBool(ruleRateLimit),
		wafOptionPrefix + "rule_concurrency_limit":       strconv.FormatBool(ruleConcurrencyLimit),
		wafOptionPrefix + "rule_ip_blacklist":            strconv.FormatBool(request.Rules.IPBlacklist),
		wafOptionPrefix + "ip_blacklist":                 strings.Join(ipBlacklist, "\n"),
		wafOptionPrefix + "ip_whitelist":                 strings.Join(ipWhitelist, "\n"),
		wafOptionPrefix + "exclude_paths":                strings.Join(excludePaths, "\n"),
		wafOptionPrefix + "body_exclude_paths":           strings.Join(bodyExcludePaths, "\n"),
		wafOptionPrefix + "inspect_body":                 strconv.FormatBool(request.InspectBody),
		wafOptionPrefix + "body_limit_kb":                strconv.Itoa(request.BodyLimitKB),
		wafOptionPrefix + "capture_body_enabled":         strconv.FormatBool(request.CaptureBody.Enabled),
		wafOptionPrefix + "capture_body_max_kb":          strconv.Itoa(request.CaptureBody.MaxKB),
		wafOptionPrefix + "capture_body_max_total_mb":    strconv.Itoa(request.CaptureBody.MaxTotalMB),
		wafOptionPrefix + "capture_body_retention_days":  strconv.Itoa(request.CaptureBody.RetentionDays),
		wafOptionPrefix + "rate_limit_count":             strconv.Itoa(request.RateLimit.Count),
		wafOptionPrefix + "rate_limit_window_seconds":    strconv.Itoa(request.RateLimit.WindowSeconds),
		wafOptionPrefix + "concurrency_limit":            strconv.Itoa(request.ConcurrencyLimit.Count),
		wafOptionPrefix + "auto_ban_enabled":             strconv.FormatBool(request.AutoBan.Enabled),
		wafOptionPrefix + "auto_ban_threshold":           strconv.Itoa(request.AutoBan.Threshold),
		wafOptionPrefix + "auto_ban_window_seconds":      strconv.Itoa(request.AutoBan.WindowSeconds),
		wafOptionPrefix + "auto_ban_duration_seconds":    strconv.Itoa(request.AutoBan.DurationSeconds),
		wafOptionPrefix + "auto_ban_cc_duration_seconds": strconv.Itoa(request.AutoBan.CcDurationSeconds),
		wafOptionPrefix + "custom_rules":                 string(customRulesJSON),
		wafOptionPrefix + "retention_days":               strconv.Itoa(request.RetentionDays),
		wafOptionPrefix + "max_records":                  strconv.Itoa(request.MaxRecords),
	}
	return values, nil
}

func validateWAFPaths(values []string) ([]string, error) {
	if len(values) > wafMaxPathListEntries {
		return nil, errWAF("at most 500 paths are allowed per list")
	}
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if !strings.HasPrefix(value, "/") {
			return nil, errWAF("path must start with /: " + value)
		}
		if len(value) > wafMaxPathLength {
			return nil, errWAF("path is too long: " + value)
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out, nil
}

func splitWAFList(value string) []string {
	out := make([]string, 0)
	for line := range strings.SplitSeq(value, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func parseIntQuery(c *gin.Context, key string, fallback int) (int, error) {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return fallback, nil
	}
	return strconv.Atoi(raw)
}

func parseInt64Query(c *gin.Context, key string) (int64, error) {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return 0, nil
	}
	return strconv.ParseInt(raw, 10, 64)
}

// errWAF 是接口参数错误的轻量载体，避免为每种错误单独定义类型。
type errWAF string

func (e errWAF) Error() string { return string(e) }
