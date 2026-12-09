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
/** 防护模式：block 拦截、monitor 仅记录。 */
export type WAFMode = 'block' | 'monitor'

/** 自定义规则与拦截记录使用的处置动作。 */
export type WAFAction = 'block' | 'monitor'

/** 自定义规则条件之间的组合方式：any 任一命中、all 全部命中。 */
export type WAFMatch = 'any' | 'all'

/** 内置规则 ID，与后端 `rules` 对象的键一一对应。 */
export type WAFBuiltinRuleId =
  | 'ip_blacklist'
  | 'probe_path'
  | 'path_traversal'
  | 'scanner_ua'
  | 'sql_injection'
  | 'xss'
  | 'command_injection'
  | 'rate_limit'
  | 'concurrency_limit'

/** 自定义规则正文检测位置。 */
export type WAFConditionField =
  | 'path'
  | 'query'
  | 'ua'
  | 'header'
  | 'body'
  | 'ip'

/** 自定义规则条件比较方式。 */
export type WAFConditionOperator =
  | 'contains'
  | 'prefix'
  | 'suffix'
  | 'equals'
  | 'regex'
  | 'cidr'

/** 内置规则开关集合。 */
export type WAFRuleSwitches = Record<WAFBuiltinRuleId, boolean>

/** 一条自定义规则条件；field 为 header 时需带 header_name。 */
export type WAFCondition = {
  field: WAFConditionField
  operator: WAFConditionOperator
  value: string
  header_name?: string
}

/** 一条自定义规则，最多 3 个条件。 */
export type WAFCustomRule = {
  id: string
  name: string
  enabled: boolean
  action: WAFAction
  match: WAFMatch
  methods: string[]
  conditions: WAFCondition[]
}

/** CC 速率限制配置；enabled 与 rules.rate_limit 同值镜像。 */
export type WAFRateLimit = {
  enabled: boolean
  count: number
  window_seconds: number
}

/** CC 并发限制配置；enabled 与 rules.concurrency_limit 同值镜像。 */
export type WAFConcurrencyLimit = {
  enabled: boolean
  count: number
}

/** 攻击次数封禁配置：窗口内命中阈值次即封禁该 IP。 */
export type WAFAutoBan = {
  enabled: boolean
  threshold: number
  window_seconds: number
  /** 其他规则命中时的封禁时长（秒）。 */
  duration_seconds: number
  /** CC 速率或并发命中时的封禁时长（秒）。 */
  cc_duration_seconds: number
}

/** 被拦截正文的落盘配置；中继正文永远不采集。 */
export type WAFCaptureBody = {
  enabled: boolean
  max_kb: number
  max_total_mb: number
  retention_days: number
}

/** PUT /api/waf/settings 接收的完整配置对象。 */
export type WAFSettings = {
  enabled: boolean
  mode: WAFMode
  rules: WAFRuleSwitches
  ip_blacklist: string[]
  ip_whitelist: string[]
  exclude_paths: string[]
  body_exclude_paths: string[]
  inspect_body: boolean
  body_limit_kb: number
  capture_body: WAFCaptureBody
  rate_limit: WAFRateLimit
  concurrency_limit: WAFConcurrencyLimit
  auto_ban: WAFAutoBan
  custom_rules: WAFCustomRule[]
  retention_days: number
  max_records: number
}

/** 按规则分组的统计行。 */
export type WAFStatsRule = {
  rule_id: string
  blocked: number
  monitored: number
}

/** 命中次数最多的客户端 IP。 */
export type WAFStatsTopIP = {
  ip: string
  count: number
}

/** GET /api/waf/stats 的统计数据。 */
export type WAFStats = {
  window_hours: number
  blocked: number
  monitored: number
  total: number
  by_rule: WAFStatsRule[]
  top_ips?: WAFStatsTopIP[]
}

/** 记录存储概览。 */
export type WAFStorage = {
  records_total: number
  oldest_created_at: number
}

/** GET /api/waf/overview 与 PUT /api/waf/settings 的返回数据。 */
export type WAFOverview = WAFSettings & {
  client_ip: string
  stats: WAFStats
  storage: WAFStorage
}

/** 一条拦截记录，created_at 为 Unix 秒。 */
export type WAFRecord = {
  id: number
  created_at: number
  ip: string
  method: string
  path: string
  query: string
  body: string
  /** 完整正文落盘后的文件名；空字符串表示这次没有采集。 */
  body_file: string
  /** 落盘字节数。 */
  body_bytes: number
  /** 是否因超过上限或读取超时而截断。 */
  body_truncated: boolean
  rule_id: string
  rule_name: string
  category: string
  action: WAFAction
  severity: string
  /** 这次请求真实返回给客户端的状态码。 */
  status: number
  /** 规则命中时 WAF 本应返回的状态码（block 403 / CC 429）。 */
  waf_status: number
  user_agent: string
  request_id: string
  matched: string
  host: string
}

/** 一条生效中的自动封禁，时间均为 Unix 秒。 */
export type WAFBan = {
  ip: string
  since: number
  expires_at: number
  hits: number
  blocked: number
  last_rule_id: string
  last_path: string
  last_seen_at: number
}

/** GET /api/waf/bans 的返回数据。 */
export type WAFBanList = {
  items: WAFBan[]
  total: number
}

/** 拦截记录分页结果。 */
export type WAFRecordList = {
  items: WAFRecord[]
  total: number
  page: number
  page_size: number
}

/** 记录筛选条件，空字符串表示不筛选。 */
export type WAFRecordFilters = {
  rule: string
  action: WAFAction | ''
  ip: string
  path: string
  start?: number
  end?: number
}

/** 实际发给后端的记录查询参数，空筛选会被剔除。 */
export type WAFRecordQuery = {
  page: number
  page_size: number
  rule?: string
  action?: WAFAction
  ip?: string
  path?: string
  start?: number
  end?: number
}

/** 后端统一响应包。 */
export type WAFApiResponse<T> = {
  success: boolean
  message?: string
  data?: T
}

/** 保存选项：optimistic 为 true 时先更新草稿，失败再回滚。 */
export type WAFSaveOptions = {
  optimistic?: boolean
}

/** 人机校验的生效动作，与后端中间件的挂载点一一对应。 */
export type WAFHumanCheckAction =
  | 'login'
  | 'register'
  | 'send_email'
  | 'reset_password'

/** 人机校验各生效动作的开关集合。 */
export type WAFHumanCheckActions = Record<WAFHumanCheckAction, boolean>

/** 人机校验的可编辑配置，也就是 PUT /api/waf/human-check 的完整请求体。 */
export type WAFHumanCheckSettings = {
  enabled: boolean
  mode: WAFMode
  difficulty: number
  challenge_ttl_seconds: number
  actions: WAFHumanCheckActions
}

/** 按动作分组的通过 / 拒绝次数；action 为后端动作代码。 */
export type WAFHumanCheckActionStats = {
  action: string
  passed: number
  rejected: number
}

/** 按拒绝原因分组的次数；reason 为后端原因代码，前端按已知映射展示。 */
export type WAFHumanCheckReasonStats = {
  reason: string
  count: number
}

/** 拒绝次数最多的客户端 IP。 */
export type WAFHumanCheckTopIP = {
  ip: string
  passed: number
  rejected: number
}

/** 最近窗口内的人机校验统计；observed 为 monitor 模式下判拒仍放行的次数。 */
export type WAFHumanCheckStats = {
  window_hours: number
  passed: number
  rejected: number
  observed: number
  by_action: WAFHumanCheckActionStats[]
  by_reason: WAFHumanCheckReasonStats[]
  top_ips: WAFHumanCheckTopIP[]
  started_at: number
}

/** GET /api/waf/human-check 与 PUT 的返回数据：配置 + 统计。 */
export type WAFHumanCheckOverview = WAFHumanCheckSettings & {
  stats: WAFHumanCheckStats
}
