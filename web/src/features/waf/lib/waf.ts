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
import type { TFunction } from 'i18next'

import type {
  WAFBuiltinRuleId,
  WAFCondition,
  WAFConditionField,
  WAFConditionOperator,
  WAFCustomRule,
  WAFOverview,
  WAFRecordFilters,
  WAFRecordQuery,
  WAFRuleSwitches,
  WAFSettings,
} from '../types'

/** 内置规则的展示元信息；name/description 同时是 i18n 键。 */
export type WAFRuleMeta = {
  id: WAFBuiltinRuleId
  name: string
  description: string
  severity: 'high' | 'medium'
}

/**
 * 内置规则的展示顺序即引擎的判定顺序：先从便宜的、能立即终止的规则开始，
 * 再跑高危内容规则，最后才是 UA 这种极易伪造的宽泛特征。
 * 一条请求同时命中多条规则时，记录里写下的是排在前面的那条。
 */
export const WAF_BUILTIN_RULES: readonly WAFRuleMeta[] = [
  {
    id: 'ip_blacklist',
    name: 'IP Blacklist',
    description:
      'Blocks client IPs on the blacklist below. CIDR ranges are supported.',
    severity: 'high',
  },
  {
    id: 'rate_limit',
    name: 'CC Rate Limit',
    description:
      'Limits requests per client IP in a fixed window. Exceeding requests get 429.',
    severity: 'medium',
  },
  {
    id: 'concurrency_limit',
    name: 'CC Concurrency Limit',
    description:
      'Limits in-flight requests per client IP. Exceeding requests get 429.',
    severity: 'medium',
  },
  {
    id: 'probe_path',
    name: 'Sensitive Path Probing',
    description:
      'Blocks probes for sensitive paths such as .env, .git and admin panels.',
    severity: 'medium',
  },
  {
    id: 'path_traversal',
    name: 'Path Traversal',
    description:
      'Blocks ../ and encoded traversal attempts in the path and query.',
    severity: 'high',
  },
  {
    id: 'sql_injection',
    name: 'SQL Injection',
    description:
      'Blocks SQL injection patterns in the path, query and inspected request body.',
    severity: 'high',
  },
  {
    id: 'xss',
    name: 'XSS',
    description:
      'Blocks cross-site scripting patterns in the path, query and inspected request body.',
    severity: 'high',
  },
  {
    id: 'command_injection',
    name: 'Command Injection',
    description:
      'Blocks shell and command injection patterns in the path, query and inspected request body.',
    severity: 'high',
  },
  {
    id: 'scanner_ua',
    name: 'Scanner User-Agent',
    description: 'Blocks known vulnerability scanners by User-Agent.',
    severity: 'medium',
  },
]

/**
 * 把拦截记录里的规则 ID 翻成当前语言的展示名。
 *
 * 内置规则的英文名同时是 i18n 键，所以一律以内置列表按 ID 现算译文，不信任
 * 后端存进记录里的 `rule_name`——那是后端写死的英文，中文界面会照着显示英文。
 * `ip_banned` 是自动封禁（后端 RuleAutoBan），`custom:<id>` 是自定义规则，
 * 后者只有用户自己填的规则名可用，因此回退到记录里的 rule_name。
 */
export function wafRuleLabel(
  t: TFunction,
  ruleId: string,
  fallbackName = ''
): string {
  const id = ruleId.trim()
  const fallback = fallbackName.trim()
  if (!id) {
    return fallback || '-'
  }
  if (id === 'ip_banned') {
    return t('Auto IP ban')
  }
  const builtin = WAF_BUILTIN_RULES.find((rule) => rule.id === id)
  if (builtin) {
    return t(builtin.name)
  }
  if (fallback) {
    return fallback
  }
  return id.startsWith('custom:') ? t('Custom rule') : id
}

/** 自定义规则可用的检测位置，值即后端协议字段。 */
export const WAF_CONDITION_FIELDS: readonly WAFConditionField[] = [
  'path',
  'query',
  'ua',
  'header',
  'body',
  'ip',
]

/** 自定义规则可用的比较方式，值即后端协议字段。 */
export const WAF_CONDITION_OPERATORS: readonly WAFConditionOperator[] = [
  'contains',
  'prefix',
  'suffix',
  'equals',
  'regex',
  'cidr',
]

/** 每条自定义规则最多可加的条件数。 */
export const WAF_MAX_CONDITIONS = 3

/** 数值项允许区间，与设计稿第 5 节保持一致。 */
export const WAF_NUMBER_RANGES = {
  'rate_limit.count': { min: 1, max: 100_000 },
  'rate_limit.window_seconds': { min: 10, max: 3_600 },
  'concurrency_limit.count': { min: 1, max: 1_024 },
  'auto_ban.threshold': { min: 1, max: 10_000 },
  'auto_ban.window_seconds': { min: 10, max: 86_400 },
  'auto_ban.duration_seconds': { min: 60, max: 604_800 },
  'auto_ban.cc_duration_seconds': { min: 60, max: 604_800 },
  body_limit_kb: { min: 1, max: 1_024 },
  'capture_body.max_kb': { min: 1, max: 65_536 },
  'capture_body.max_total_mb': { min: 64, max: 102_400 },
  'capture_body.retention_days': { min: 1, max: 90 },
  retention_days: { min: 1, max: 90 },
  max_records: { min: 1_000, max: 1_000_000 },
} as const

/** 数值项键名。 */
export type WAFNumberKey = keyof typeof WAF_NUMBER_RANGES

/** 取区间内合法整数。 */
export function isWafNumberInRange(key: WAFNumberKey, value: number): boolean {
  const range = WAF_NUMBER_RANGES[key]
  return Number.isInteger(value) && value >= range.min && value <= range.max
}

/** 把数字收敛到合法区间，非法输入落到下界。 */
export function clampWafNumber(key: WAFNumberKey, value: number): number {
  const range = WAF_NUMBER_RANGES[key]
  if (!Number.isFinite(value)) return range.min
  return Math.min(range.max, Math.max(range.min, Math.round(value)))
}

/** 草稿里全部数值项是否都可直接保存。 */
export function isWafNumbersValid(settings: WAFSettings): boolean {
  return (
    isWafNumberInRange('body_limit_kb', settings.body_limit_kb) &&
    isWafNumberInRange('capture_body.max_kb', settings.capture_body.max_kb) &&
    isWafNumberInRange(
      'capture_body.max_total_mb',
      settings.capture_body.max_total_mb
    ) &&
    isWafNumberInRange(
      'capture_body.retention_days',
      settings.capture_body.retention_days
    ) &&
    isWafNumberInRange('rate_limit.count', settings.rate_limit.count) &&
    isWafNumberInRange(
      'rate_limit.window_seconds',
      settings.rate_limit.window_seconds
    ) &&
    isWafNumberInRange(
      'concurrency_limit.count',
      settings.concurrency_limit.count
    ) &&
    isWafNumberInRange('auto_ban.threshold', settings.auto_ban.threshold) &&
    isWafNumberInRange(
      'auto_ban.window_seconds',
      settings.auto_ban.window_seconds
    ) &&
    isWafNumberInRange(
      'auto_ban.duration_seconds',
      settings.auto_ban.duration_seconds
    ) &&
    isWafNumberInRange(
      'auto_ban.cc_duration_seconds',
      settings.auto_ban.cc_duration_seconds
    ) &&
    isWafNumberInRange('retention_days', settings.retention_days) &&
    isWafNumberInRange('max_records', settings.max_records)
  )
}

/** 统计已启用的内置规则数量。 */
export function countEnabledRules(rules: WAFRuleSwitches): number {
  return Object.values(rules).filter(Boolean).length
}

/** 文本域内容按行拆成数组；保留空行，保存时再清洗。 */
export function splitWafLines(text: string): string[] {
  return text.split('\n').map((line) => line.replace(/\r$/, ''))
}

/** 数组还原成多行文本。 */
export function joinWafLines(values: string[]): string {
  return values.join('\n')
}

/** 去掉空行与首尾空白，用于提交前的清洗。 */
export function cleanWafLines(values: string[]): string[] {
  return values.map((value) => value.trim()).filter(Boolean)
}

/** 逗号分隔的方法列表转成大写去重的数组。 */
export function parseWafMethods(text: string): string[] {
  const methods = text
    .split(',')
    .map((method) => method.trim().toUpperCase())
    .filter(Boolean)
  return [...new Set(methods)]
}

/** 条件摘要里展示的值最长长度。 */
const MAX_SUMMARY_VALUE_LENGTH = 40

/** 截断过长的条件值，避免表格被撑开。 */
function summarizeValue(value: string): string {
  if (value.length <= MAX_SUMMARY_VALUE_LENGTH) return value
  return `${value.slice(0, MAX_SUMMARY_VALUE_LENGTH - 1)}…`
}

/** 单条条件拼成可读文本，例如 `path prefix "/v1/chat"`。 */
export function describeCondition(condition: WAFCondition): string {
  const value = `"${summarizeValue(condition.value)}"`
  if (condition.field === 'header') {
    const name = condition.header_name?.trim() || '?'
    return `header ${name} ${condition.operator} ${value}`
  }
  return `${condition.field} ${condition.operator} ${value}`
}

/** 规则的全部条件按 any/all 拼接。 */
export function describeRuleConditions(
  rule: Pick<WAFCustomRule, 'match' | 'conditions'>
): string {
  const joiner = rule.match === 'all' ? ' AND ' : ' OR '
  return rule.conditions.map(describeCondition).join(joiner)
}

/** 规则摘要：方法列表 + 条件组合，allMethods 由调用方传入已翻译文案。 */
export function describeCustomRule(
  rule: Pick<WAFCustomRule, 'methods' | 'match' | 'conditions'>,
  allMethods: string
): string {
  const methods = rule.methods.length > 0 ? rule.methods.join(', ') : allMethods
  return `${methods} · ${describeRuleConditions(rule)}`
}

/** 校验正则条件是否可编译，非法正则在保存前就拦下。 */
export function isValidRegex(pattern: string): boolean {
  try {
    new RegExp(pattern)
    return true
  } catch {
    return false
  }
}

/** 新建自定义规则的默认值。 */
export function createEmptyCustomRule(): WAFCustomRule {
  return {
    id: '',
    name: '',
    enabled: true,
    action: 'block',
    match: 'all',
    methods: ['POST'],
    conditions: [{ field: 'path', operator: 'prefix', value: '' }],
  }
}

/** 新建条件行的默认值。 */
export function createEmptyCondition(): WAFCondition {
  return { field: 'path', operator: 'contains', value: '' }
}

/** 规范化一条规则：去空白、方法大写去重、最多 3 个条件。 */
export function normalizeCustomRule(rule: WAFCustomRule): WAFCustomRule {
  return {
    id: rule.id,
    name: rule.name.trim(),
    enabled: rule.enabled,
    action: rule.action,
    match: rule.match,
    methods: [
      ...new Set(
        rule.methods
          .map((method) => method.trim().toUpperCase())
          .filter(Boolean)
      ),
    ],
    conditions: rule.conditions
      .slice(0, WAF_MAX_CONDITIONS)
      .map((condition) => {
        const value = condition.value.trim()
        if (condition.field === 'header') {
          return {
            field: condition.field,
            operator: condition.operator,
            value,
            header_name: (condition.header_name ?? '').trim(),
          }
        }
        return {
          field: condition.field,
          operator: condition.operator,
          value,
        }
      }),
  }
}

/**
 * 把草稿整理成 PUT 的完整请求体：清洗多行文本、收敛数值区间，
 * 并让 rate_limit/concurrency_limit 的 enabled 跟 rules 里的权威开关一致。
 */
export function toWafPayload(settings: WAFSettings): WAFSettings {
  return {
    enabled: settings.enabled,
    mode: settings.mode,
    rules: { ...settings.rules },
    ip_blacklist: cleanWafLines(settings.ip_blacklist),
    ip_whitelist: cleanWafLines(settings.ip_whitelist),
    exclude_paths: cleanWafLines(settings.exclude_paths),
    body_exclude_paths: cleanWafLines(settings.body_exclude_paths),
    inspect_body: settings.inspect_body,
    body_limit_kb: clampWafNumber('body_limit_kb', settings.body_limit_kb),
    capture_body: {
      enabled: settings.capture_body.enabled,
      max_kb: clampWafNumber(
        'capture_body.max_kb',
        settings.capture_body.max_kb
      ),
      max_total_mb: clampWafNumber(
        'capture_body.max_total_mb',
        settings.capture_body.max_total_mb
      ),
      retention_days: clampWafNumber(
        'capture_body.retention_days',
        settings.capture_body.retention_days
      ),
    },
    rate_limit: {
      enabled: settings.rules.rate_limit,
      count: clampWafNumber('rate_limit.count', settings.rate_limit.count),
      window_seconds: clampWafNumber(
        'rate_limit.window_seconds',
        settings.rate_limit.window_seconds
      ),
    },
    concurrency_limit: {
      enabled: settings.rules.concurrency_limit,
      count: clampWafNumber(
        'concurrency_limit.count',
        settings.concurrency_limit.count
      ),
    },
    auto_ban: {
      enabled: settings.auto_ban.enabled,
      threshold: clampWafNumber(
        'auto_ban.threshold',
        settings.auto_ban.threshold
      ),
      window_seconds: clampWafNumber(
        'auto_ban.window_seconds',
        settings.auto_ban.window_seconds
      ),
      duration_seconds: clampWafNumber(
        'auto_ban.duration_seconds',
        settings.auto_ban.duration_seconds
      ),
      cc_duration_seconds: clampWafNumber(
        'auto_ban.cc_duration_seconds',
        settings.auto_ban.cc_duration_seconds
      ),
    },
    custom_rules: settings.custom_rules.map(normalizeCustomRule),
    retention_days: clampWafNumber('retention_days', settings.retention_days),
    max_records: clampWafNumber('max_records', settings.max_records),
  }
}

/** 从 overview 里取出可编辑配置，剔除 client_ip/stats/storage。 */
export function toWafSettings(overview: WAFOverview): WAFSettings {
  const defaultRateLimit = {
    enabled: Boolean(overview.rules?.rate_limit),
    count: 600,
    window_seconds: 60,
  }
  return {
    enabled: Boolean(overview.enabled),
    mode: overview.mode === 'block' ? 'block' : 'monitor',
    rules: {
      ip_blacklist: Boolean(overview.rules?.ip_blacklist),
      probe_path: Boolean(overview.rules?.probe_path),
      path_traversal: Boolean(overview.rules?.path_traversal),
      scanner_ua: Boolean(overview.rules?.scanner_ua),
      sql_injection: Boolean(overview.rules?.sql_injection),
      xss: Boolean(overview.rules?.xss),
      command_injection: Boolean(overview.rules?.command_injection),
      rate_limit: Boolean(overview.rules?.rate_limit),
      concurrency_limit: Boolean(overview.rules?.concurrency_limit),
    },
    ip_blacklist: [...(overview.ip_blacklist ?? [])],
    ip_whitelist: [...(overview.ip_whitelist ?? [])],
    exclude_paths: [...(overview.exclude_paths ?? [])],
    body_exclude_paths: [...(overview.body_exclude_paths ?? [])],
    inspect_body: Boolean(overview.inspect_body),
    body_limit_kb: overview.body_limit_kb ?? 64,
    capture_body: {
      enabled: Boolean(overview.capture_body?.enabled),
      max_kb: overview.capture_body?.max_kb ?? 8_192,
      max_total_mb: overview.capture_body?.max_total_mb ?? 1_024,
      retention_days: overview.capture_body?.retention_days ?? 7,
    },
    rate_limit: {
      enabled: overview.rate_limit?.enabled ?? defaultRateLimit.enabled,
      count: overview.rate_limit?.count ?? defaultRateLimit.count,
      window_seconds:
        overview.rate_limit?.window_seconds ?? defaultRateLimit.window_seconds,
    },
    concurrency_limit: {
      enabled:
        overview.concurrency_limit?.enabled ??
        Boolean(overview.rules?.concurrency_limit),
      count: overview.concurrency_limit?.count ?? 16,
    },
    auto_ban: {
      enabled: Boolean(overview.auto_ban?.enabled),
      threshold: overview.auto_ban?.threshold ?? 20,
      window_seconds: overview.auto_ban?.window_seconds ?? 600,
      duration_seconds: overview.auto_ban?.duration_seconds ?? 3_600,
      cc_duration_seconds: overview.auto_ban?.cc_duration_seconds ?? 600,
    },
    custom_rules: (overview.custom_rules ?? []).map((rule) => ({
      id: rule.id ?? '',
      name: rule.name ?? '',
      enabled: Boolean(rule.enabled),
      action: rule.action === 'monitor' ? 'monitor' : 'block',
      match: rule.match === 'any' ? 'any' : 'all',
      methods: [...(rule.methods ?? [])],
      conditions: (rule.conditions ?? []).map((condition) => ({
        field: condition.field,
        operator: condition.operator,
        value: condition.value ?? '',
        ...(condition.field === 'header'
          ? { header_name: condition.header_name ?? '' }
          : {}),
      })),
    })),
    retention_days: overview.retention_days ?? 7,
    max_records: overview.max_records ?? 50_000,
  }
}

/** 记录筛选转成查询参数：剔除空值并规范化分页。 */
export function toWafRecordQuery(
  filters: WAFRecordFilters,
  page: number,
  pageSize: number
): WAFRecordQuery {
  const query: WAFRecordQuery = {
    page: Math.max(1, Math.floor(page)),
    page_size: Math.min(100, Math.max(1, Math.floor(pageSize))),
  }
  const rule = filters.rule?.trim()
  if (rule) query.rule = rule
  if (filters.action === 'block' || filters.action === 'monitor') {
    query.action = filters.action
  }
  const ip = filters.ip?.trim()
  if (ip) query.ip = ip
  const path = filters.path?.trim()
  if (path) query.path = path
  if (typeof filters.start === 'number') query.start = filters.start
  if (typeof filters.end === 'number') query.end = filters.end
  return query
}
