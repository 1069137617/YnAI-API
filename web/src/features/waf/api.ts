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
import { api } from '@/lib/api'
import {
  createServerError,
  requireServerSuccess,
} from '@/lib/server-error-message'

import type {
  WAFApiResponse,
  WAFBanList,
  WAFHumanCheckActions,
  WAFHumanCheckOverview,
  WAFHumanCheckSettings,
  WAFHumanCheckStats,
  WAFOverview,
  WAFRecordList,
  WAFRecordQuery,
  WAFSettings,
  WAFStats,
} from './types'

/** overview 查询键，保存成功后直接用返回的 overview 覆盖缓存。 */
export const WAF_OVERVIEW_QUERY_KEY = ['waf', 'overview'] as const

/** 统计查询键前缀。 */
export const WAF_STATS_QUERY_KEY = ['waf', 'stats'] as const

/** 拦截记录查询键前缀。 */
export const WAF_RECORDS_QUERY_KEY = ['waf', 'records'] as const

/** 拉取 WAF 总览：配置 + 当前识别 IP + 统计 + 存储信息。 */
export async function getWafOverview(): Promise<WAFOverview> {
  const response =
    await api.get<WAFApiResponse<WAFOverview>>('/api/waf/overview')
  const data = requireServerSuccess(response.data).data
  if (!data) {
    throw createServerError(response.data, 'WAF settings could not be loaded.')
  }
  return data
}

/** 全量替换保存配置，返回保存后的总览。 */
export async function updateWafSettings(
  settings: WAFSettings
): Promise<WAFOverview> {
  const response = await api.put<WAFApiResponse<WAFOverview>>(
    '/api/waf/settings',
    settings
  )
  const data = requireServerSuccess(response.data).data
  if (!data) {
    throw createServerError(response.data, 'WAF settings could not be saved.')
  }
  return data
}

/** 分页查询拦截记录。 */
export async function listWafRecords(
  params: WAFRecordQuery
): Promise<WAFRecordList> {
  const response = await api.get<WAFApiResponse<WAFRecordList>>(
    '/api/waf/records',
    { params }
  )
  const data = requireServerSuccess(response.data).data
  if (!data) {
    throw createServerError(response.data, 'WAF records could not be loaded.')
  }
  return {
    items: data.items ?? [],
    total: data.total ?? 0,
    page: data.page ?? params.page,
    page_size: data.page_size ?? params.page_size,
  }
}

/** 拉取最近 N 小时的命中统计。 */
export async function getWafStats(hours: number): Promise<WAFStats> {
  const response = await api.get<WAFApiResponse<WAFStats>>('/api/waf/stats', {
    params: { hours },
  })
  const data = requireServerSuccess(response.data).data
  if (!data) {
    throw createServerError(
      response.data,
      'WAF statistics could not be loaded.'
    )
  }
  return {
    window_hours: data.window_hours ?? hours,
    blocked: data.blocked ?? 0,
    monitored: data.monitored ?? 0,
    total: data.total ?? 0,
    by_rule: data.by_rule ?? [],
    top_ips: data.top_ips,
  }
}

/** 封禁名单查询键。 */
export const WAF_BANS_QUERY_KEY = ['waf', 'bans'] as const

/** 拉取当前生效的自动封禁名单。 */
export async function listWafBans(): Promise<WAFBanList> {
  const response = await api.get<WAFApiResponse<WAFBanList>>('/api/waf/bans')
  const data = requireServerSuccess(response.data).data
  if (!data) {
    throw createServerError(response.data, 'Bans could not be loaded.')
  }
  return { items: data.items ?? [], total: data.total ?? 0 }
}

/** 解除单个 IP 的封禁，返回该 IP 之前是否在封禁名单里。 */
export async function unbanWafIp(ip: string): Promise<boolean> {
  const response = await api.delete<WAFApiResponse<{ removed: boolean }>>(
    `/api/waf/bans/${encodeURIComponent(ip)}`
  )
  const data = requireServerSuccess(response.data).data
  return data?.removed ?? false
}

/** 清空封禁名单，返回清掉的条数。 */
export async function clearWafBans(): Promise<number> {
  const response =
    await api.delete<WAFApiResponse<{ removed: number }>>('/api/waf/bans')
  const data = requireServerSuccess(response.data).data
  return data?.removed ?? 0
}

/** 清空全部拦截记录，返回删除条数。 */
export async function clearWafRecords(): Promise<number> {
  const response =
    await api.delete<WAFApiResponse<{ deleted: number }>>('/api/waf/records')
  const data = requireServerSuccess(response.data).data
  return data?.deleted ?? 0
}

/** 拉取一条记录落盘的完整正文；没有采集时后端返回 404。 */
export async function fetchWafRecordBody(
  id: number,
  download = false
): Promise<Blob> {
  const response = await api.get<Blob>(`/api/waf/records/${id}/body`, {
    params: download ? { download: 1 } : undefined,
    responseType: 'blob',
    skipErrorHandler: true,
  })
  return response.data
}

/** 人机校验配置与统计查询键，保存成功后直接用返回值覆盖缓存。 */
export const WAF_HUMAN_CHECK_QUERY_KEY = ['waf', 'human-check'] as const

/** 人机校验接口的原始结构：字段可能缺失，读取时统一兜底。 */
type WAFHumanCheckResponse = {
  enabled?: boolean
  mode?: string
  difficulty?: number
  challenge_ttl_seconds?: number
  actions?: Partial<WAFHumanCheckActions>
  stats?: Partial<WAFHumanCheckStats>
}

/** 把接口返回收敛成完整结构，避免老后端缺字段时页面崩溃。 */
function normalizeHumanCheck(
  response: WAFHumanCheckResponse
): WAFHumanCheckOverview {
  const stats = response.stats
  return {
    enabled: Boolean(response.enabled),
    mode: response.mode === 'block' ? 'block' : 'monitor',
    difficulty: response.difficulty ?? 3,
    challenge_ttl_seconds: response.challenge_ttl_seconds ?? 120,
    actions: {
      login: Boolean(response.actions?.login),
      register: Boolean(response.actions?.register),
      send_email: Boolean(response.actions?.send_email),
      reset_password: Boolean(response.actions?.reset_password),
    },
    stats: {
      window_hours: stats?.window_hours ?? 24,
      passed: stats?.passed ?? 0,
      rejected: stats?.rejected ?? 0,
      observed: stats?.observed ?? 0,
      by_action: stats?.by_action ?? [],
      by_reason: stats?.by_reason ?? [],
      top_ips: stats?.top_ips ?? [],
      started_at: stats?.started_at ?? 0,
    },
  }
}

/** 拉取人机校验配置与最近窗口的通过 / 拒绝统计。 */
export async function getWafHumanCheck(): Promise<WAFHumanCheckOverview> {
  const response = await api.get<WAFApiResponse<WAFHumanCheckResponse>>(
    '/api/waf/human-check'
  )
  const data = requireServerSuccess(response.data).data
  if (!data) {
    throw createServerError(response.data, 'Human check could not be loaded.')
  }
  return normalizeHumanCheck(data)
}

/** 全量替换人机校验配置，返回保存后的配置与统计。 */
export async function updateWafHumanCheck(
  settings: WAFHumanCheckSettings
): Promise<WAFHumanCheckOverview> {
  const response = await api.put<WAFApiResponse<WAFHumanCheckResponse>>(
    '/api/waf/human-check',
    settings
  )
  const data = requireServerSuccess(response.data).data
  if (!data) {
    throw createServerError(
      response.data,
      'Human check settings could not be saved.'
    )
  }
  return normalizeHumanCheck(data)
}
