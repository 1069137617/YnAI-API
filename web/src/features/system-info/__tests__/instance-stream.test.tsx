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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import {
  SYSTEM_INSTANCE_QUERY_KEY,
  useSystemInstanceStream,
} from '../use-system-instance-stream'

// WebSocket 与取令牌都是浏览器/网络边界，只有它们可以被替换。
vi.mock('../api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../api')>()
  return {
    ...actual,
    getDashboardStreamToken: async () => 'test-token',
    systemInstanceSocketUrl: () =>
      'ws://localhost/api/system-info/instances/ws',
  }
})

type Listener = (event: { data?: string }) => void

class FakeSocket {
  static opened: FakeSocket[] = []
  readonly url: string
  readonly protocols: string[]
  private listeners = new Map<string, Listener[]>()

  constructor(url: string, protocols: string[]) {
    this.url = url
    this.protocols = protocols
    FakeSocket.opened.push(this)
  }

  addEventListener(type: string, listener: Listener) {
    const existing = this.listeners.get(type) ?? []
    existing.push(listener)
    this.listeners.set(type, existing)
  }

  close() {
    this.emit('close', {})
  }

  emit(type: string, event: { data?: string }) {
    for (const listener of this.listeners.get(type) ?? []) {
      listener(event)
    }
  }

  pushSnapshot(instances: unknown[]) {
    this.emit('message', {
      data: JSON.stringify({ type: 'snapshot', instances }),
    })
  }
}

let client: QueryClient

function Probe() {
  const stream = useSystemInstanceStream(true)
  return <span data-testid='status'>{stream.status}</span>
}

function renderProbe() {
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={client}>
      <Probe />
    </QueryClientProvider>
  )
}

async function lastSocket() {
  await act(async () => {})
  const socket = FakeSocket.opened.at(-1)
  expect(socket).toBeDefined()
  return socket as FakeSocket
}

beforeEach(() => {
  FakeSocket.opened = []
  vi.stubGlobal('WebSocket', FakeSocket)
})

afterEach(() => {
  vi.unstubAllGlobals()
  client?.clear()
})

it('writes the pushed heartbeat snapshot into the instances query and reports live', async () => {
  renderProbe()
  const socket = await lastSocket()

  await act(async () => {
    socket.emit('open', {})
  })
  expect(screen.getByTestId('status')).toHaveTextContent('live')
  expect(socket.protocols).toEqual(['newapi-dash-token.test-token'])

  await act(async () => {
    socket.pushSnapshot([
      {
        node_name: 'node-a',
        status: 'online',
        stale_after_seconds: 90,
        started_at: 1,
        last_seen_at: 2,
        info: {
          resources: {
            network: {
              upstream_bytes_per_second: 100,
              downstream_bytes_per_second: 200,
            },
          },
        },
      },
    ])
  })

  const cached = client.getQueryData(SYSTEM_INSTANCE_QUERY_KEY)
  expect(cached).toHaveLength(1)
  expect(cached).toMatchObject([{ node_name: 'node-a', status: 'online' }])
})

it('reports reconnecting and opens a new socket after the connection drops', async () => {
  vi.useFakeTimers()
  try {
    renderProbe()
    const first = await lastSocket()

    await act(async () => {
      first.emit('open', {})
    })
    await act(async () => {
      first.close()
    })
    expect(screen.getByTestId('status')).toHaveTextContent('reconnecting')

    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000)
    })
    expect(FakeSocket.opened.length).toBeGreaterThan(1)
  } finally {
    vi.useRealTimers()
  }
})
