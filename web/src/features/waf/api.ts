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

/** 清空全部拦截记录，返回删除条数。 */
export async function clearWafRecords(): Promise<number> {
  const response =
    await api.delete<WAFApiResponse<{ deleted: number }>>('/api/waf/records')
  const data = requireServerSuccess(response.data).data
  return data?.deleted ?? 0
}
