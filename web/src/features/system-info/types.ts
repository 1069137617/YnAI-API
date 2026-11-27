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
export type SystemInstanceStatus = 'online' | 'stale'

export type SystemInstanceInfo = {
  schema_version?: number
  node?: {
    name?: string
    source?: string
    manually_configured?: boolean
    should_configure_manually?: boolean
    [key: string]: unknown
  }
  role?: {
    is_master?: boolean
    [key: string]: unknown
  }
  runtime?: {
    version?: string
    goos?: string
    goarch?: string
    started_at?: number
    [key: string]: unknown
  }
  host?: {
    hostname?: string
    [key: string]: unknown
  }
  resources?: {
    cpu?: {
      usage_percent?: number
      [key: string]: unknown
    }
    memory?: {
      usage_percent?: number
      [key: string]: unknown
    }
    storage?: {
      total_bytes?: number
      used_bytes?: number
      free_bytes?: number
      used_percent?: number
      [key: string]: unknown
    }
    /** Upstream is what this node sends (Tx), downstream what it receives (Rx). */
    network?: {
      upstream_bytes_per_second?: number
      downstream_bytes_per_second?: number
      upstream_bytes_total?: number
      downstream_bytes_total?: number
      [key: string]: unknown
    }
    [key: string]: unknown
  }
  /** What this node last loaded, per sync topic. */
  sync?: Record<
    string,
    {
      revision: number
      applied_at: number
      error?: string
      errors?: Record<string, string>
    }
  >
  [key: string]: unknown
}

export type SystemInstance = {
  node_name: string
  status: SystemInstanceStatus
  stale_after_seconds: number
  started_at: number
  last_seen_at: number
  info?: SystemInstanceInfo
}

export type SystemInstanceListResponse = {
  success: boolean
  message: string
  data?: SystemInstance[]
}

export type SystemInstanceDeleteResponse = {
  success: boolean
  message: string
  data?: {
    deleted_count: number
  }
}

export type NodeSyncTopicState = {
  synced: boolean
  applied_at: number
  error: string
  /** Per-item load failures, such as plugins, by item key. */
  errors: Record<string, string>
}

export type NodeSyncNode = {
  node_name: string
  online: boolean
  topics: Record<string, NodeSyncTopicState>
}

export type NodeSync = {
  topics: Array<{
    topic: string
    revision: number
    updated_at: number
    updated_by: string
  }>
  nodes: NodeSyncNode[]
}

export type NodeSyncResponse = {
  success: boolean
  message: string
  data?: Partial<NodeSync>
}

export type SystemTaskHistoryDeleteResponse = {
  success: boolean
  message: string
  data?: { deleted_count: number }
}

// 实时日志：字段与后端 logger.StreamLine 对齐，level 决定前端配色。
export type SystemLogLine = {
  seq: number
  ts?: string
  level: string
  message: string
  status?: number
  latency?: string
  ip?: string
  request_id?: string
  tag?: string
}

export type SystemLogStreamMessage =
  | { type: 'meta'; node?: string; version?: string; buffered?: number }
  | { type: 'log'; line: SystemLogLine }
  | { type: 'dropped'; count: number }

export type SystemLogRecentResponse = {
  success: boolean
  message: string
  data?: {
    node: string
    version: string
    lines: SystemLogLine[]
    latest_seq: number
  }
}

/** Pushed over WebSocket on every heartbeat; the array is the full snapshot. */
export type SystemInstanceStreamMessage = {
  type: 'snapshot'
  instances?: SystemInstance[]
  server_time?: number
}
