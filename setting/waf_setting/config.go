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
package waf_setting

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

// WAFSetting 是内置 WAF 的持久化配置。所有字段都是扁平标量，因为配置注册表
// 只展平顶层字段；结构化数据（自定义规则、路径列表）以字符串形式存放。
type WAFSetting struct {
	Enabled bool   `json:"enabled"`
	Mode    string `json:"mode"` // monitor | block

	RuleSQLInjection     bool `json:"rule_sql_injection"`
	RuleXSS              bool `json:"rule_xss"`
	RulePathTraversal    bool `json:"rule_path_traversal"`
	RuleCommandInjection bool `json:"rule_command_injection"`
	RuleScannerUserAgent bool `json:"rule_scanner_ua"`
	RuleProbePath        bool `json:"rule_probe_path"`
	RuleRateLimit        bool `json:"rule_rate_limit"`
	RuleConcurrencyLimit bool `json:"rule_concurrency_limit"`
	RuleIPBlacklist      bool `json:"rule_ip_blacklist"`

	IPBlacklist string `json:"ip_blacklist"` // newline separated addresses / CIDRs
	IPWhitelist string `json:"ip_whitelist"` // newline separated addresses / CIDRs

	ExcludePaths     string `json:"exclude_paths"`      // newline separated prefixes, all rules skipped
	BodyExcludePaths string `json:"body_exclude_paths"` // newline separated prefixes, body rules skipped

	InspectBody bool `json:"inspect_body"`
	BodyLimitKB int  `json:"body_limit_kb"`

	// 正文采集：把被拦截的控制面请求正文完整落到磁盘文件，记录里只存文件名。
	// 中继正文（/v1 等）永远不采集，见 pkg/waf/capture.go。
	CaptureBodyEnabled       bool `json:"capture_body_enabled"`
	CaptureBodyMaxKB         int  `json:"capture_body_max_kb"`
	CaptureBodyMaxTotalMB    int  `json:"capture_body_max_total_mb"`
	CaptureBodyRetentionDays int  `json:"capture_body_retention_days"`

	RateLimitCount         int `json:"rate_limit_count"`
	RateLimitWindowSeconds int `json:"rate_limit_window_seconds"`
	ConcurrencyLimit       int `json:"concurrency_limit"`

	// 攻击次数封禁：窗口内命中规则达到阈值即封禁该 IP，封禁期内一律 403。
	AutoBanEnabled         bool `json:"auto_ban_enabled"`
	AutoBanThreshold       int  `json:"auto_ban_threshold"`
	AutoBanWindowSeconds   int  `json:"auto_ban_window_seconds"`
	AutoBanDurationSeconds int  `json:"auto_ban_duration_seconds"`
	// CC（速率/并发）命中是流量特征而非攻击意图：NAT 后面的正常客户端、
	// HTTP/2 下并行加载的浏览器都能把按 IP 的计数打满，所以单独用一个更短
	// 的封禁时长。设为 0 表示 CC 命中只计数不封禁。
	AutoBanCCDurationSeconds int `json:"auto_ban_cc_duration_seconds"`

	CustomRules string `json:"custom_rules"` // JSON array of waf.CustomRule

	RetentionDays int `json:"retention_days"`
	MaxRecords    int `json:"max_records"`
}

const (
	ModeMonitor = "monitor"
	ModeBlock   = "block"

	DefaultExcludePaths     = "/api/waf/\n/api/system-info/logs/ws\n/api/system-info/instances/ws\n/api/status"
	DefaultBodyExcludePaths = "/v1/\n/v1beta/\n/mj/\n/pg/\n/api/user/login\n/api/user/register\n/api/user/reset\n/api/user/auth/\n/api/user/passkey/\n/api/user/login/passkey/\n/api/setup\n/api/oauth/\n/api/verify\n/api/user/2fa"
)

// defaultWAFSetting 默认让网关保持安全：模块装好但不生效；开启后也只观察，
// 直到运营把模式切到 block。
var defaultWAFSetting = WAFSetting{
	Enabled:                  false,
	Mode:                     ModeMonitor,
	RuleSQLInjection:         true,
	RuleXSS:                  true,
	RulePathTraversal:        true,
	RuleCommandInjection:     true,
	RuleScannerUserAgent:     true,
	RuleProbePath:            true,
	RuleRateLimit:            true,
	RuleConcurrencyLimit:     false,
	RuleIPBlacklist:          true,
	IPBlacklist:              "",
	IPWhitelist:              "",
	ExcludePaths:             DefaultExcludePaths,
	BodyExcludePaths:         DefaultBodyExcludePaths,
	InspectBody:              true,
	BodyLimitKB:              64,
	CaptureBodyEnabled:       true,
	CaptureBodyMaxKB:         8192,
	CaptureBodyMaxTotalMB:    1024,
	CaptureBodyRetentionDays: 7,
	RateLimitCount:           600,
	RateLimitWindowSeconds:   60,
	ConcurrencyLimit:         16,
	AutoBanEnabled:           false,
	AutoBanThreshold:         20,
	AutoBanWindowSeconds:     600,
	AutoBanDurationSeconds:   3600,
	AutoBanCCDurationSeconds: 600,
	CustomRules:              "[]",
	RetentionDays:            7,
	MaxRecords:               50000,
}

var wafSetting = defaultWAFSetting

func init() {
	config.GlobalConfig.Register("waf", &wafSetting)
}

// GetWAFSetting 在选项锁内返回一份拷贝。配置注册表的所有写入都发生在
// common.OptionMapRWMutex 写锁内（model.updateOptionMap），因此读锁内拷贝
// 不会看到更新到一半的结构体。
func GetWAFSetting() WAFSetting {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	return wafSetting
}

// Default 返回内置默认值，管理接口在某个键从未落库时使用。
func Default() WAFSetting {
	return defaultWAFSetting
}
