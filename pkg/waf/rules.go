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

import "regexp"

const (
	RuleIPBlacklist      = "ip_blacklist"
	RuleProbePath        = "probe_path"
	RulePathTraversal    = "path_traversal"
	RuleScannerUserAgent = "scanner_ua"
	RuleSQLInjection     = "sql_injection"
	RuleXSS              = "xss"
	RuleCommandInjection = "command_injection"
	RuleRateLimit        = "rate_limit"
	RuleConcurrencyLimit = "concurrency_limit"

	CategoryCustom = "custom"
)

type builtinRule struct {
	name     string
	category string
	severity string
}

var builtinRules = map[string]builtinRule{
	RuleIPBlacklist:      {name: "IP deny list", category: "ip", severity: "high"},
	RuleProbePath:        {name: "Sensitive path probe", category: "probe", severity: "high"},
	RulePathTraversal:    {name: "Path traversal", category: "traversal", severity: "high"},
	RuleScannerUserAgent: {name: "Scanner user agent", category: "bot", severity: "medium"},
	RuleSQLInjection:     {name: "SQL injection", category: "sqli", severity: "high"},
	RuleXSS:              {name: "Cross-site scripting", category: "xss", severity: "medium"},
	RuleCommandInjection: {name: "Command injection", category: "rce", severity: "high"},
	RuleRateLimit:        {name: "Request rate limit", category: "cc", severity: "high"},
	RuleConcurrencyLimit: {name: "Concurrent request limit", category: "cc", severity: "high"},
}

// 下面的正则刻意只匹配高置信度特征。普通文本、模型 prompt 和代码片段不能
// 触发它们——block 模式下的一次误报就会拒掉付费用户。
var (
	probePathPattern = regexp.MustCompile(`(?i)(?:^|/)(?:\.env(?:\.[^/]*)?|\.git(?:/|$)|\.svn(?:/|$)|wp-admin(?:/|$)|wp-login\.php$|phpmyadmin(?:/|$)|pma(?:/|$)|\.ssh(?:/|$)|id_rsa$|\.aws/credentials$|\.DS_Store$|server-status$|actuator(?:/|$)|swagger-ui(?:\.html)?$|config\.(?:php|json|ya?ml)\.(?:bak|old|swp|save)$|(?:backup|dump)\.(?:sql|zip|tar\.gz|rar|7z)$)`)

	pathTraversalPattern = regexp.MustCompile(`(?i)(?:\.\./|\.\.\\|%2e%2e(?:%2f|/|\\)|%252e%252e|(?:^|/)etc/passwd\b|/proc/self/environ|boot\.ini|win\.ini|/windows/system32/)`)

	sqlInjectionPattern = regexp.MustCompile(`(?i)(?:\bunion\b[\s/*+]+(?:all\b[\s/*+]+)?\bselect\b|'\s*(?:or|and)\s+'?\d+'?\s*(?:=|<>|!=|>|<)\s*'?\d+|\b(?:sleep|benchmark|pg_sleep)\s*\(\s*\d+\s*\)|\binformation_schema\b|\bxp_cmdshell\b|\binto\s+(?:out|dump)file\b|\bload_file\s*\(|\bwaitfor\s+delay\b|;\s*(?:drop|truncate|alter)\s+(?:table|database)\b)`)

	xssPattern = regexp.MustCompile(`(?i)(?:<\s*script\b|javascript\s*:|<\s*iframe\b|<\s*svg\b[^>]*\bon\w+\s*=|\bon(?:error|load|click|mouseover|focus|submit|pointerover|animationstart)\s*=|\bdocument\s*\.\s*cookie\b|<\s*img\b[^>]*\bonerror\s*=|data\s*:\s*text/html|<\s*meta\s+http-equiv)`)

	commandInjectionPattern = regexp.MustCompile(`(?i)(?:;\s*(?:wget|curl|bash|sh|nc|ncat|python|perl|ruby|powershell)\b|\|\s*(?:bash|sh|nc|ncat)\b|&&\s*(?:wget|curl|bash|sh|nc|ncat|powershell)\b|\$\(\s*(?:id|whoami|uname|cat|ls|curl|wget)\b|\b(?:cmd|powershell)\.exe\b|/bin/(?:ba)?sh\b|\$\{jndi:)`)

	scannerUserAgentPattern = regexp.MustCompile(`(?i)\b(?:sqlmap|nikto|nmap|masscan|acunetix|nessus|openvas|dirbuster|dirb|gobuster|wpscan|nuclei|zgrab|zmeu|havij|fimap|xray|awvs|appscan|w3af|whatweb|ffuf|feroxbuster|joomscan|droopescan|netsparker|burpsuite|burp\s?suite|qualys|immuniweb|hydra|medusa|patator)\b`)
)
