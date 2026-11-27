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
import type { SystemTaskFilters } from '@/features/system-settings/types'
import { api, getFreshAuthHeaders } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import type {
  NodeSync,
  NodeSyncResponse,
  SystemInstanceDeleteResponse,
  SystemInstanceListResponse,
  SystemLogRecentResponse,
  SystemTaskHistoryDeleteResponse,
} from './types'

/** Each sync topic and whether every node has loaded its latest change. */
export async function getNodeSync(): Promise<NodeSync> {
  const res = await api.get<NodeSyncResponse>('/api/system-info/sync')
  const sync = requireServerSuccess(res.data).data
  return { topics: sync?.topics ?? [], nodes: sync?.nodes ?? [] }
}

export async function listSystemInstances() {
  const res = await api.get<SystemInstanceListResponse>(
    '/api/system-info/instances'
  )
  return res.data
}

export async function deleteStaleSystemInstances() {
  const res = await api.delete<SystemInstanceDeleteResponse>(
    '/api/system-info/stale-instances'
  )
  return res.data
}

export async function deleteStaleSystemInstance(nodeName: string) {
  const res = await api.delete<SystemInstanceDeleteResponse>(
    `/api/system-info/instances/${encodeURIComponent(nodeName)}`
  )
  return res.data
}

export async function deleteSystemTaskHistory(
  filters: Pick<SystemTaskFilters, 'type' | 'status'>
) {
  const res = await api.delete<SystemTaskHistoryDeleteResponse>(
    '/api/system-task/history',
    { params: filters }
  )
  return res.data
}

// ============================================================================
// Live logs
// ============================================================================

// 后端 middleware.DashboardWebSocketTokenProtocolPrefix 必须保持一致。
export const DASHBOARD_SOCKET_PROTOCOL_PREFIX = 'newapi-dash-token.'

function dashboardSocketUrl(path: string) {
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  return `${protocol}//${window.location.host}${path}`
}

/** 实时日志流地址。 */
export function systemLogSocketUrl() {
  return dashboardSocketUrl('/api/system-info/logs/ws')
}

/** 实例心跳流地址：节点状态、最新心跳与上下行带宽都从这里推送。 */
export function systemInstanceSocketUrl() {
  return dashboardSocketUrl('/api/system-info/instances/ws')
}

/**
 * 取出当前可用的仪表盘访问令牌。WebSocket 握手不能自定义请求头，只能把令牌
 * 塞进 Sec-WebSocket-Protocol 子协议，因此这里需要和 REST 请求用同一份令牌。
 */
export async function getDashboardStreamToken() {
  const headers = await getFreshAuthHeaders()
  return (headers.Authorization ?? '').replace(/^Bearer\s+/i, '')
}

/**
 * 轮询兜底：按游标增量拉取日志行。反代挡住 WebSocket 升级时由前端自动启用。
 */
export async function getRecentSystemLogs(afterSeq: number, limit = 300) {
  const res = await api.get<SystemLogRecentResponse>(
    '/api/system-info/logs/recent',
    {
      params: { after_seq: afterSeq, limit },
      // 轮询不能被 GET 去重合并，否则会拿到上一轮的响应。
      disableDuplicate: true,
    }
  )
  return res.data
}
