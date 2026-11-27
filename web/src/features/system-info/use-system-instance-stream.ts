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
import { useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useState } from 'react'

import {
  DASHBOARD_SOCKET_PROTOCOL_PREFIX,
  getDashboardStreamToken,
  systemInstanceSocketUrl,
} from './api'
import type { SystemInstanceStreamMessage } from './types'

export type SystemInstanceStreamStatus =
  | 'paused'
  | 'connecting'
  | 'live'
  | 'reconnecting'
  | 'polling'

/** Shown by the panel while it falls back to REST polling. */
export const INSTANCE_POLL_INTERVAL_MS = 30_000

/** The query the panel reads; the stream writes snapshots into it. */
export const SYSTEM_INSTANCE_QUERY_KEY = ['system-info', 'instances']

// 连续失败到这个次数后启用轮询兜底，同时继续按退避重试 WebSocket。
const WS_FAILURES_BEFORE_POLLING = 3
const MAX_BACKOFF_MS = 15_000

type UseSystemInstanceStreamResult = {
  status: SystemInstanceStreamStatus
  reconnect: () => void
}

/**
 * 订阅部署内各节点的状态、最新心跳与上下行带宽。
 *
 * 主通道是 WebSocket（令牌放在 Sec-WebSocket-Protocol 子协议里，浏览器的
 * WebSocket 无法自定义请求头）；握手被反代拦截或频繁断开时降级为轮询，期间
 * 仍按退避重试 WebSocket，一旦恢复就切回推送并停掉轮询。
 */
export function useSystemInstanceStream(
  enabled: boolean
): UseSystemInstanceStreamResult {
  const queryClient = useQueryClient()
  const [status, setStatus] = useState<SystemInstanceStreamStatus>(
    enabled ? 'connecting' : 'paused'
  )
  const [reconnectNonce, setReconnectNonce] = useState(0)

  useEffect(() => {
    if (!enabled) {
      setStatus('paused')
      return
    }

    let cancelled = false
    let socket: WebSocket | null = null
    let retryTimer: number | undefined
    let failures = 0

    const scheduleReconnect = () => {
      if (cancelled) return
      failures += 1
      setStatus(
        failures >= WS_FAILURES_BEFORE_POLLING ? 'polling' : 'reconnecting'
      )
      const delay = Math.min(
        1000 * 2 ** Math.min(failures - 1, 4),
        MAX_BACKOFF_MS
      )
      retryTimer = window.setTimeout(() => void connect(), delay)
    }

    const connect = async () => {
      if (cancelled) return
      setStatus(failures === 0 ? 'connecting' : 'reconnecting')

      let token = ''
      try {
        token = await getDashboardStreamToken()
      } catch {
        if (!cancelled) setStatus('polling')
        return
      }
      if (cancelled) return
      if (!token) {
        setStatus('polling')
        return
      }

      let ws: WebSocket
      try {
        ws = new WebSocket(systemInstanceSocketUrl(), [
          DASHBOARD_SOCKET_PROTOCOL_PREFIX + token,
        ])
      } catch {
        scheduleReconnect()
        return
      }
      socket = ws

      ws.addEventListener('open', () => {
        if (cancelled) {
          ws.close()
          return
        }
        failures = 0
        setStatus('live')
      })

      ws.addEventListener('message', (event: MessageEvent) => {
        let message: SystemInstanceStreamMessage
        try {
          message = JSON.parse(
            String(event.data)
          ) as SystemInstanceStreamMessage
        } catch {
          return
        }
        if (message.type !== 'snapshot' || !Array.isArray(message.instances)) {
          return
        }
        queryClient.setQueryData(SYSTEM_INSTANCE_QUERY_KEY, message.instances)
        setStatus('live')
      })

      ws.addEventListener('error', () => {
        // 浏览器随后一定会触发 close，这里不做重试，避免双重重连。
      })

      ws.addEventListener('close', () => {
        socket = null
        scheduleReconnect()
      })
    }

    void connect()

    return () => {
      cancelled = true
      if (retryTimer !== undefined) window.clearTimeout(retryTimer)
      socket?.close()
    }
  }, [enabled, reconnectNonce, queryClient])

  const reconnect = useCallback(() => {
    setReconnectNonce((nonce) => nonce + 1)
  }, [])

  return { status, reconnect }
}
