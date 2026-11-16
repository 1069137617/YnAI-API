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

// 日志展示层的纯函数：只影响面板怎么显示，不改变服务端写入的日志内容。

// 耗时统一收敛到两三位有效数字：7.475583069s 这种原始值会挤爆右列，
// 且对排查没有额外意义。
export function formatLatency(latency?: string) {
  if (!latency) return ''
  const match = /^([\d.]+)\s*(ns|µs|us|ms|s)$/.exec(latency.trim())
  if (!match) return latency
  const value = Number(match[1])
  if (!Number.isFinite(value)) return latency
  const unit = match[2] === 'us' ? 'µs' : match[2]
  switch (unit) {
    case 's':
      return `${value.toFixed(2)}s`
    case 'ms':
      return `${value < 10 ? value.toFixed(2) : value.toFixed(1)}ms`
    case 'µs':
      return `${Math.round(value)}µs`
    case 'ns':
      return `${Math.round(value)}ns`
    default:
      return latency
  }
}

// 在文本里找出第一个 {...} 片段（跳过字符串内部的括号），用于把日志里内嵌的
// JSON（例如 record consume log 的 params）格式化后再展示。
export function findJSONObject(text: string, start: number): string | null {
  let depth = 0
  let inString = false
  let escaped = false
  for (let i = start; i < text.length; i += 1) {
    const char = text[i]
    if (inString) {
      if (escaped) escaped = false
      else if (char === '\\') escaped = true
      else if (char === '"') inString = false
      continue
    }
    if (char === '"') inString = true
    else if (char === '{') depth += 1
    else if (char === '}') {
      depth -= 1
      if (depth === 0) return text.slice(start, i + 1)
    }
  }
  return null
}

/**
 * 展开时把内嵌 JSON 重新缩进，长日志才读得下去。
 * 解析失败（例如 Go 的 map 打印格式）就原样返回。
 */
export function prettifyMessage(message: string) {
  const maxJSON = 20_000
  if (message.length > 40_000) return message
  const start = message.indexOf('{')
  if (start === -1) return message
  const raw = findJSONObject(message, start)
  if (!raw || raw.length > maxJSON) return message
  try {
    const parsed: unknown = JSON.parse(raw)
    if (typeof parsed !== 'object' || parsed === null) return message
    const pretty = JSON.stringify(parsed, null, 2)
    if (pretty === raw) return message
    const prefix = message.slice(0, start)
    const suffix = message.slice(start + raw.length).trim()
    return `${prefix}${pretty}${suffix ? `\n${suffix}` : ''}`
  } catch {
    return message
  }
}

const CONSUME_LOG_PREFIX = 'record consume log: '

function toNumber(value: unknown): number | null {
  if (typeof value === 'number' && Number.isFinite(value)) return value
  if (typeof value === 'string' && value.trim() !== '') {
    const parsed = Number(value)
    if (Number.isFinite(parsed)) return parsed
  }
  return null
}

function toText(value: unknown): string {
  return typeof value === 'string' ? value.trim() : ''
}

function formatCount(value: number) {
  return value.toLocaleString('en-US')
}

function formatDuration(ms: number) {
  if (ms >= 1000) return `${(ms / 1000).toFixed(2)}s`
  return `${Math.round(ms)}ms`
}

/**
 * 记账日志的 params 是一大段 JSON（渠道、计费、命中规则、上游路由全在里面），
 * 直接铺在面板里会把整页刷屏。折叠状态下只抽出运维最常看的几个字段，
 * 展开仍然显示完整原文，复制的也是原文。
 */
export function summarizeLogMessage(message: string) {
  if (!message.startsWith(CONSUME_LOG_PREFIX)) return message
  const body = message.slice(CONSUME_LOG_PREFIX.length)
  const paramsIndex = body.indexOf('params=')
  if (paramsIndex === -1) return message
  const jsonStart = body.indexOf('{', paramsIndex)
  if (jsonStart === -1) return message
  const raw = findJSONObject(body, jsonStart)
  if (!raw || raw.length > 20_000) return message

  let params: Record<string, unknown>
  try {
    const parsed: unknown = JSON.parse(raw)
    if (
      typeof parsed !== 'object' ||
      parsed === null ||
      Array.isArray(parsed)
    ) {
      return message
    }
    params = parsed as Record<string, unknown>
  } catch {
    return message
  }

  const parts: string[] = []
  const userId = /userId=(\d+)/.exec(body.slice(0, paramsIndex))?.[1]
  if (userId) parts.push(`userId=${userId}`)
  const model = toText(params.model_name)
  if (model) parts.push(`model=${model}`)
  const prompt = toNumber(params.prompt_tokens)
  if (prompt !== null) parts.push(`prompt=${formatCount(prompt)}`)
  const completion = toNumber(params.completion_tokens)
  if (completion !== null) parts.push(`completion=${formatCount(completion)}`)
  const cacheRead = toNumber(params.cache_read_tokens)
  if (cacheRead) parts.push(`cache_read=${formatCount(cacheRead)}`)
  const quota = toNumber(params.quota)
  if (quota !== null) parts.push(`quota=${formatCount(quota)}`)
  const elapsed =
    toNumber(params.use_time_ms) ??
    (toNumber(params.use_time_seconds) !== null
      ? (toNumber(params.use_time_seconds) as number) * 1000
      : null)
  if (elapsed !== null && elapsed >= 0) {
    parts.push(`elapsed=${formatDuration(elapsed)}`)
  }
  const other =
    params.other && typeof params.other === 'object'
      ? (params.other as Record<string, unknown>)
      : null
  const frt = other ? toNumber(other.frt) : null
  // 首字延迟缺失时上游链路会回填负数哨兵值，这种值对排查没有意义。
  if (frt !== null && frt > 0) parts.push(`frt=${formatDuration(frt)}`)
  const group = toText(params.group)
  if (group) parts.push(`group=${group}`)

  if (parts.length === 0) return message
  return `${CONSUME_LOG_PREFIX}${parts.join(' · ')}`
}
