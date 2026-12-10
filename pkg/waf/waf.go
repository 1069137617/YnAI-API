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
package waf

import (
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/waf_setting"
)

const (
	ModeMonitor = "monitor"
	ModeBlock   = "block"

	ActionBlock   = "block"
	ActionMonitor = "monitor"

	StatusBlocked   = http.StatusForbidden
	StatusRateLimit = http.StatusTooManyRequests
)

// Config 是校验后的 WAF 配置，与网络传输层无关。管理接口把它持久化成
// 扁平选项，Build 再编译成 Runtime。
type Config struct {
	Enabled bool
	Mode    string
	Rules   map[string]bool

	IPBlacklist []string
	IPWhitelist []string

	ExcludePaths     []string
	BodyExcludePaths []string

	InspectBody    bool
	BodyLimitBytes int

	RateLimitCount   int
	RateLimitWindow  time.Duration
	ConcurrencyLimit int

	// 攻击次数封禁：阈值内命中 BanThreshold 次即封禁该 IP BanDuration 时长。
	// CC 命中另算时长 BanCCDuration，为 0 时 CC 只计数不封禁。
	BanEnabled    bool
	BanThreshold  int
	BanWindow     time.Duration
	BanDuration   time.Duration
	BanCCDuration time.Duration

	CustomRules []CustomRule
}

// Hit 描述一次规则命中。中间件用它生成响应并落库；引擎本身不碰数据库和 gin。
type Hit struct {
	RuleID     string
	RuleName   string
	Category   string
	Severity   string
	Matched    string
	Field      string
	Action     string
	Status     int
	RetryAfter int
}

// Runtime 是不可变的编译快照，外加每 IP 的 CC 计数。计数放在快照之外，
// 这样改规则不会重置当前窗口。
type Runtime struct {
	enabled bool
	mode    string

	rules map[string]bool

	ipBlacklist []netip.Prefix
	ipWhitelist []netip.Prefix

	excludePaths     []string
	bodyExcludePaths []string

	inspectBody    bool
	bodyLimitBytes int

	rateLimitCount   int
	rateLimitWindow  time.Duration
	concurrencyLimit int

	customMetrics []compiledRule // rules without body conditions
	customBody    []compiledRule // rules with at least one body condition

	banEnabled    bool
	banThreshold  int
	banWindow     time.Duration
	banDuration   time.Duration
	banCCDuration time.Duration

	limits *limitState
	// bans 是进程级共享的封禁状态：改配置会重建运行时，但封禁名单必须保留，
	// 否则运营保存一次设置就等于把所有自动封禁清零。
	bans *banState
}

type requestView struct {
	method string
	path   string
	query  string
	ua     string
	ip     netip.Addr
}

// Build 编译配置。非法地址、CIDR 和自定义规则会被跳过：持久化配置可能被
// 绕过管理接口直接修改，而错误的 WAF 配置绝不能让网关挂掉。
func Build(cfg Config) *Runtime {
	rt := &Runtime{
		enabled:          cfg.Enabled,
		mode:             normalizeMode(cfg.Mode),
		rules:            normalizeRules(cfg.Rules),
		ipBlacklist:      parseIPList(cfg.IPBlacklist),
		ipWhitelist:      parseIPList(cfg.IPWhitelist),
		excludePaths:     normalizePathList(cfg.ExcludePaths),
		bodyExcludePaths: normalizePathList(cfg.BodyExcludePaths),
		inspectBody:      cfg.InspectBody,
		bodyLimitBytes:   clampInt(cfg.BodyLimitBytes, 0, 1024*1024),
		rateLimitCount:   cfg.RateLimitCount,
		rateLimitWindow:  cfg.RateLimitWindow,
		concurrencyLimit: cfg.ConcurrencyLimit,
		banEnabled:       cfg.BanEnabled,
		banThreshold:     clampInt(cfg.BanThreshold, 0, 100000),
		banWindow:        cfg.BanWindow,
		banDuration:      cfg.BanDuration,
		banCCDuration:    cfg.BanCCDuration,
		limits:           newLimitState(),
		bans:             sharedBanState,
	}
	for _, rule := range cfg.CustomRules {
		compiled, ok := compileCustomRule(rule)
		if !ok {
			continue
		}
		if compiled.hasBody {
			rt.customBody = append(rt.customBody, compiled)
		} else {
			rt.customMetrics = append(rt.customMetrics, compiled)
		}
	}
	return rt
}

func normalizeMode(mode string) string {
	if strings.EqualFold(mode, ModeBlock) {
		return ModeBlock
	}
	return ModeMonitor
}

func normalizeRules(rules map[string]bool) map[string]bool {
	out := map[string]bool{
		RuleIPBlacklist:      true,
		RuleProbePath:        true,
		RulePathTraversal:    true,
		RuleScannerUserAgent: true,
		RuleSQLInjection:     true,
		RuleXSS:              true,
		RuleCommandInjection: true,
		RuleRateLimit:        true,
		RuleConcurrencyLimit: false,
	}
	for key, value := range rules {
		out[key] = value
	}
	return out
}

func normalizePathList(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		out = append(out, value)
	}
	return out
}

func clampInt(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func (r *Runtime) Enabled() bool { return r != nil && r.enabled }

func (r *Runtime) Mode() string { return r.mode }

func (r *Runtime) BodyLimit() int {
	if r == nil {
		return 0
	}
	return r.bodyLimitBytes
}

func (r *Runtime) RuleEnabled(ruleID string) bool {
	if r == nil {
		return false
	}
	return r.rules[ruleID]
}

// PathExcluded 表示该路径是否跳过所有规则（包括 CC 限制）。
func (r *Runtime) PathExcluded(path string) bool {
	for _, prefix := range r.excludePaths {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func (r *Runtime) pathBodyExcluded(path string) bool {
	for _, prefix := range r.bodyExcludePaths {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func (r *Runtime) IPWhitelisted(ip string) bool {
	addr, ok := parseIP(ip)
	if !ok {
		return false
	}
	return prefixContains(r.ipWhitelist, addr)
}

func parseIP(value string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(value))
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}

func parseIPList(values []string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if prefix, err := netip.ParsePrefix(value); err == nil {
			out = append(out, prefix.Masked())
			continue
		}
		if addr, ok := parseIP(value); ok {
			out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
		}
	}
	return out
}

func prefixContains(prefixes []netip.Prefix, addr netip.Addr) bool {
	for _, prefix := range prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// ShouldInspectBody 表示是否可以扫描该请求正文。中继正文是用户 prompt 和
// 代码，压缩/多部分正文也不是明文，这两类都跳过。
func (r *Runtime) ShouldInspectBody(req *http.Request) bool {
	if r == nil || !r.inspectBody || r.bodyLimitBytes <= 0 {
		return false
	}
	if req.Body == nil || req.Body == http.NoBody {
		return false
	}
	switch req.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return false
	}
	if req.Header.Get("Content-Encoding") != "" {
		return false
	}
	if r.pathBodyExcluded(req.URL.Path) {
		return false
	}
	contentType := strings.ToLower(req.Header.Get("Content-Type"))
	switch {
	case strings.HasPrefix(contentType, "multipart/"),
		strings.HasPrefix(contentType, "image/"),
		strings.HasPrefix(contentType, "video/"),
		strings.HasPrefix(contentType, "audio/"),
		strings.HasPrefix(contentType, "application/octet-stream"),
		strings.HasPrefix(contentType, "application/pdf"),
		strings.HasPrefix(contentType, "application/zip"):
		return false
	}
	return true
}

// concurrencyPathPrefixes 是参与并发计数的路径前缀，只覆盖业务接口。静态
// 资源和页面在 HTTP/2 下天然并行加载，把它们算进并发等于让正常用户自己
// 把自己的页面拦掉。
var concurrencyPathPrefixes = []string{"/api/", "/v1", "/mj/", "/pg/"}

// Acquire 应用 CC 限制。返回的 release 必须在请求结束后恰好调用一次；
// 命中为 nil 表示请求可以继续。速率限制对所有路径生效，并发限制只统计
// 业务接口。
func (r *Runtime) Acquire(ip, path string, now time.Time) (func(), *Hit) {
	if r == nil || r.limits == nil {
		return func() {}, nil
	}
	if r.rules[RuleRateLimit] && r.rateLimitCount > 0 && r.rateLimitWindow > 0 {
		if exceeded, retryAfter := r.limits.rateExceeded(ip, r.rateLimitCount, r.rateLimitWindow, now); exceeded {
			return func() {}, r.ccHit(RuleRateLimit, retryAfter)
		}
	}
	scoped := slices.ContainsFunc(concurrencyPathPrefixes, func(prefix string) bool {
		return strings.HasPrefix(path, prefix)
	})
	if scoped && r.rules[RuleConcurrencyLimit] && r.concurrencyLimit > 0 {
		release, exceeded := r.limits.acquireInflight(ip, r.concurrencyLimit)
		if exceeded {
			return func() {}, r.ccHit(RuleConcurrencyLimit, 1)
		}
		return release, nil
	}
	return func() {}, nil
}

// EvaluateMeta 只检查请求行、查询串和请求头，开销足够小，可在读取正文前执行。
//
// 内置规则的判定顺序就是命中时的定性顺序，遵循「先便宜终止、再高危内容、最后
// 宽泛特征」：IP 黑名单 → 自定义规则 → 敏感路径 → 路径穿越 → SQL 注入 → XSS →
// 命令注入 → 扫描器 UA。扫描器 UA 必须排在最后：UA 随便改一个字就能绕过，把它
// 放在前面会让 ProxyNotShell 这类藏在查询串里的高危载荷被提前短路，记录里只剩
// 一条 medium 的扫描器结论。自定义规则紧跟黑名单，是因为它属于运营显式配置的
// 策略，命中优先级由运营自己的规则顺序决定。
func (r *Runtime) EvaluateMeta(req *http.Request, ip string) *Hit {
	addr, _ := parseIP(ip)
	view := requestView{
		method: req.Method,
		path:   req.URL.Path,
		query:  queryText(req.URL),
		ua:     truncate(req.UserAgent(), 1024),
		ip:     addr,
	}
	if r.rules[RuleIPBlacklist] && addr.IsValid() && prefixContains(r.ipBlacklist, addr) {
		return r.newHit(RuleIPBlacklist, addr.String(), "ip", StatusBlocked)
	}
	for _, rule := range r.customMetrics {
		if !rule.matchesMethod(view.method) {
			continue
		}
		if matched, field, ok := rule.match(req, view, nil); ok {
			return r.customHit(rule, matched, field)
		}
	}
	escapedPath := req.URL.EscapedPath()
	if r.rules[RuleProbePath] {
		if matched := probePathPattern.FindString(strings.ToLower(view.path)); matched != "" {
			return r.newHit(RuleProbePath, view.path, "path", StatusBlocked)
		}
	}
	if r.rules[RulePathTraversal] {
		haystack := view.path + " " + escapedPath + " " + view.query
		if matched := pathTraversalPattern.FindString(haystack); matched != "" {
			return r.newHit(RulePathTraversal, matched, "path", StatusBlocked)
		}
	}
	if r.rules[RuleSQLInjection] {
		if matched := sqlInjectionPattern.FindString(view.query); matched != "" {
			return r.newHit(RuleSQLInjection, matched, "query", StatusBlocked)
		}
	}
	if r.rules[RuleXSS] {
		if matched := xssPattern.FindString(view.query); matched != "" {
			return r.newHit(RuleXSS, matched, "query", StatusBlocked)
		}
	}
	if r.rules[RuleCommandInjection] {
		if matched := commandInjectionPattern.FindString(view.query); matched != "" {
			return r.newHit(RuleCommandInjection, matched, "query", StatusBlocked)
		}
	}
	// 扫描器 UA 是最后的兜底规则：UA 最容易被伪造，放在高危内容规则之后，
	// 能让真正的高危载荷拿到自己的定性。
	if r.rules[RuleScannerUserAgent] {
		if matched := scannerUserAgentPattern.FindString(view.ua); matched != "" {
			return r.newHit(RuleScannerUserAgent, matched, "user_agent", StatusBlocked)
		}
	}
	return nil
}

// EvaluateBody 检查控制面请求已缓冲的正文头部。
func (r *Runtime) EvaluateBody(req *http.Request, ip string, body []byte) *Hit {
	if len(body) == 0 {
		return nil
	}
	addr, _ := parseIP(ip)
	view := requestView{
		method: req.Method,
		path:   req.URL.Path,
		query:  queryText(req.URL),
		ua:     truncate(req.UserAgent(), 1024),
		ip:     addr,
	}
	bodyText := string(body)
	for _, rule := range r.customBody {
		if !rule.matchesMethod(view.method) {
			continue
		}
		if matched, field, ok := rule.match(req, view, body); ok {
			return r.customHit(rule, matched, field)
		}
	}
	if r.rules[RuleSQLInjection] {
		if matched := sqlInjectionPattern.FindString(bodyText); matched != "" {
			return r.newHit(RuleSQLInjection, matched, "body", StatusBlocked)
		}
	}
	if r.rules[RuleXSS] {
		if matched := xssPattern.FindString(bodyText); matched != "" {
			return r.newHit(RuleXSS, matched, "body", StatusBlocked)
		}
	}
	if r.rules[RuleCommandInjection] {
		if matched := commandInjectionPattern.FindString(bodyText); matched != "" {
			return r.newHit(RuleCommandInjection, matched, "body", StatusBlocked)
		}
	}
	return nil
}

func queryText(u *url.URL) string {
	raw := truncate(u.RawQuery, 8192)
	decoded, err := url.QueryUnescape(u.RawQuery)
	if err != nil || decoded == raw {
		return raw
	}
	return truncate(raw+" "+decoded, 8192)
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}

func (r *Runtime) resolveAction(customAction string) string {
	if r.mode == ModeMonitor {
		return ActionMonitor
	}
	if customAction == ActionMonitor {
		return ActionMonitor
	}
	return ActionBlock
}

func (r *Runtime) newHit(ruleID, matched, field string, status int) *Hit {
	rule := builtinRules[ruleID]
	return &Hit{
		RuleID:   ruleID,
		RuleName: rule.name,
		Category: rule.category,
		Severity: rule.severity,
		Matched:  truncate(matched, 255),
		Field:    field,
		Action:   r.resolveAction(ActionBlock),
		Status:   status,
	}
}

func (r *Runtime) customHit(rule compiledRule, matched, field string) *Hit {
	return &Hit{
		RuleID:   customRuleID(rule.rule.Id),
		RuleName: rule.rule.Name,
		Category: CategoryCustom,
		Severity: "medium",
		Matched:  truncate(matched, 255),
		Field:    field,
		Action:   r.resolveAction(rule.rule.Action),
		Status:   StatusBlocked,
	}
}

func (r *Runtime) ccHit(ruleID string, retryAfter int) *Hit {
	rule := builtinRules[ruleID]
	return &Hit{
		RuleID:     ruleID,
		RuleName:   rule.name,
		Category:   rule.category,
		Severity:   rule.severity,
		Matched:    "",
		Field:      "ip",
		Action:     r.resolveAction(ActionBlock),
		Status:     StatusRateLimit,
		RetryAfter: retryAfter,
	}
}

// Current 返回按持久化选项重建的运行时快照。
func Current() *Runtime {
	cached := currentRuntime.Load()
	if cached != nil && !runtimeDirty.Load() {
		return cached
	}
	buildMutex.Lock()
	defer buildMutex.Unlock()
	cached = currentRuntime.Load()
	if cached != nil && !runtimeDirty.Load() {
		return cached
	}
	cached = Build(configFromSetting(waf_setting.GetWAFSetting()))
	currentRuntime.Store(cached)
	runtimeDirty.Store(false)
	return cached
}

// MarkDirty 让下一个请求重建运行时。它只改一个原子标志，因此在选项更新锁内
// 调用也是安全的。
func MarkDirty() {
	runtimeDirty.Store(true)
}

func configFromSetting(setting waf_setting.WAFSetting) Config {
	cfg := Config{
		Enabled:          setting.Enabled,
		Mode:             setting.Mode,
		Rules:            map[string]bool{},
		IPBlacklist:      splitLines(setting.IPBlacklist),
		IPWhitelist:      splitLines(setting.IPWhitelist),
		ExcludePaths:     splitLines(setting.ExcludePaths),
		BodyExcludePaths: splitLines(setting.BodyExcludePaths),
		InspectBody:      setting.InspectBody,
		BodyLimitBytes:   setting.BodyLimitKB * 1024,
		RateLimitCount:   setting.RateLimitCount,
		RateLimitWindow:  time.Duration(setting.RateLimitWindowSeconds) * time.Second,
		ConcurrencyLimit: setting.ConcurrencyLimit,
		BanEnabled:       setting.AutoBanEnabled,
		BanThreshold:     setting.AutoBanThreshold,
		BanWindow:        time.Duration(setting.AutoBanWindowSeconds) * time.Second,
		BanDuration:      time.Duration(setting.AutoBanDurationSeconds) * time.Second,
		BanCCDuration:    time.Duration(setting.AutoBanCCDurationSeconds) * time.Second,
	}
	cfg.Rules[RuleIPBlacklist] = setting.RuleIPBlacklist
	cfg.Rules[RuleProbePath] = setting.RuleProbePath
	cfg.Rules[RulePathTraversal] = setting.RulePathTraversal
	cfg.Rules[RuleScannerUserAgent] = setting.RuleScannerUserAgent
	cfg.Rules[RuleSQLInjection] = setting.RuleSQLInjection
	cfg.Rules[RuleXSS] = setting.RuleXSS
	cfg.Rules[RuleCommandInjection] = setting.RuleCommandInjection
	cfg.Rules[RuleRateLimit] = setting.RuleRateLimit
	cfg.Rules[RuleConcurrencyLimit] = setting.RuleConcurrencyLimit
	if strings.TrimSpace(setting.CustomRules) != "" {
		var rules []CustomRule
		if err := common.Unmarshal([]byte(setting.CustomRules), &rules); err == nil {
			cfg.CustomRules = rules
		}
	}
	return cfg
}

func splitLines(value string) []string {
	out := make([]string, 0)
	for line := range strings.SplitSeq(value, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

var (
	currentRuntime atomic.Pointer[Runtime]
	runtimeDirty   atomic.Bool
	buildMutex     sync.Mutex
)

func init() {
	runtimeDirty.Store(true)
}
