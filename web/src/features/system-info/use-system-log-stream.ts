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
import { useCallback, useEffect, useRef, useState } from 'react'

import {
  SYSTEM_LOG_SOCKET_PROTOCOL_PREFIX,
  getRecentSystemLogs,
  getSystemLogStreamToken,
  systemLogSocketUrl,
} from './api'
import type { SystemLogLine, SystemLogStreamMessage } from './types'

export type SystemLogStreamStatus =
  | 'paused'
  | 'connecting'
  | 'live'
  | 'reconnecting'
  | 'polling'
  | 'error'

// 只保留最近 N 行，长时间挂着页面也不会吃光内存。
const MAX_LINES = 2000
// 日志可能每秒上百行，先入队再按固定节奏批量刷新，避免高频 setState。
const FLUSH_INTERVAL_MS = 250
const POLL_INTERVAL_MS = 2000
// 连续失败到这个次数后启用轮询兜底，同时继续按退避重试 WebSocket。
const WS_FAILURES_BEFORE_POLLING = 3
const MAX_BACKOFF_MS = 15_000

type UseSystemLogStreamResult = {
  lines: SystemLogLine[]
  status: SystemLogStreamStatus
  node: string
  version: string
  dropped: number
  clear: () => void
  reconnect: () => void
}

/**
 * 订阅当前实例的实时日志。
 *
 * 主通道是 WebSocket（令牌放在 Sec-WebSocket-Protocol 子协议里，浏览器的
 * WebSocket 无法自定义请求头）；握手被反代拦截或频繁断开时自动降级为游标轮询，
 * 期间仍按退避重试 WebSocket，一旦恢复就切回推送。
 */
export function useSystemLogStream(enabled: boolean): UseSystemLogStreamResult {
  const [lines, setLines] = useState<SystemLogLine[]>([])
  const [status, setStatus] = useState<SystemLogStreamStatus>(
    enabled ? 'connecting' : 'paused'
  )
  const [node, setNode] = useState('')
  const [version, setVersion] = useState('')
  const [dropped, setDropped] = useState(0)
  const [reconnectNonce, setReconnectNonce] = useState(0)

  const pendingRef = useRef<SystemLogLine[]>([])
  const lastSeqRef = useRef(0)

  useEffect(() => {
    if (!enabled) return
    const timer = window.setInterval(() => {
      if (pendingRef.current.length === 0) return
      const batch = pendingRef.current
      pendingRef.current = []
      setLines((previous) => {
        const next = [...previous, ...batch]
        return next.length > MAX_LINES
          ? next.slice(next.length - MAX_LINES)
          : next
      })
    }, FLUSH_INTERVAL_MS)
    return () => window.clearInterval(timer)
  }, [enabled])

  useEffect(() => {
    if (!enabled) {
      setStatus('paused')
      return
    }

    let cancelled = false
    let socket: WebSocket | null = null
    let retryTimer: number | undefined
    let pollTimer: number | undefined
    let failures = 0
    let polling = false

    const append = (line: SystemLogLine) => {
      if (!line || typeof line.seq !== 'number') return
      // 重连时服务端会回放历史，靠序号去重。
      if (line.seq <= lastSeqRef.current) return
      lastSeqRef.current = line.seq
      pendingRef.current.push(line)
    }

    const stopPolling = () => {
      polling = false
      if (pollTimer !== undefined) {
        window.clearTimeout(pollTimer)
        pollTimer = undefined
      }
    }

    const poll = async () => {
      if (cancelled || !polling) return
      try {
        const response = await getRecentSystemLogs(lastSeqRef.current)
        if (cancelled || !polling) return
        if (response.success && response.data) {
          response.data.lines.forEach(append)
          if (response.data.node) setNode(response.data.node)
          if (response.data.version) setVersion(response.data.version)
          setStatus('polling')
        }
      } catch {
        // 单次轮询失败不打断整体，下一轮继续。
      }
      if (!cancelled && polling) {
        pollTimer = window.setTimeout(() => void poll(), POLL_INTERVAL_MS)
      }
    }

    const startPolling = () => {
      if (polling) return
      polling = true
      void poll()
    }

    const scheduleReconnect = () => {
      if (cancelled) return
      failures += 1
      if (failures >= WS_FAILURES_BEFORE_POLLING) startPolling()
      setStatus(polling ? 'polling' : 'reconnecting')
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
        token = await getSystemLogStreamToken()
      } catch {
        if (!cancelled) setStatus('error')
        return
      }
      if (cancelled) return
      if (!token) {
        setStatus('error')
        return
      }

      let ws: WebSocket
      try {
        ws = new WebSocket(systemLogSocketUrl(), [
          SYSTEM_LOG_SOCKET_PROTOCOL_PREFIX + token,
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
        stopPolling()
        setStatus('live')
      })

      ws.addEventListener('message', (event: MessageEvent) => {
        let message: SystemLogStreamMessage
        try {
          message = JSON.parse(String(event.data)) as SystemLogStreamMessage
        } catch {
          return
        }
        if (message.type === 'meta') {
          if (message.node) setNode(message.node)
          if (message.version) setVersion(message.version)
          return
        }
        if (message.type === 'log') {
          append(message.line)
          return
        }
        if (message.type === 'dropped' && message.count > 0) {
          setDropped((previous) => previous + message.count)
        }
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
      stopPolling()
      socket?.close()
    }
  }, [enabled, reconnectNonce])

  const clear = useCallback(() => {
    pendingRef.current = []
    setLines([])
  }, [])

  const reconnect = useCallback(() => {
    setReconnectNonce((nonce) => nonce + 1)
  }, [])

  return { lines, status, node, version, dropped, clear, reconnect }
}
