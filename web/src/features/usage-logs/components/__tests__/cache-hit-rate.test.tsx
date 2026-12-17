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
import {
  flexRender,
  getCoreRowModel,
  useReactTable,
} from '@tanstack/react-table'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import { I18nextProvider } from 'react-i18next'
import { beforeAll, expect, test, vi } from 'vitest'

import en from '@/i18n/locales/en.json'

import type { UsageLog } from '../../data/schema'
import type { LogOtherData } from '../../types'
import { useCommonLogsColumns } from '../columns/common-logs-columns'
import { UsageLogsProvider } from '../usage-logs-provider'

vi.mock('@lobehub/icons', () => ({}))

const i18n = createInstance()
beforeAll(async () => {
  await i18n.init({
    lng: 'en',
    resources: { en },
    interpolation: { escapeValue: false },
  })
})

function makeLog(other: LogOtherData, promptTokens = 154934): UsageLog {
  return {
    id: 1,
    user_id: 1,
    created_at: 1,
    type: 2,
    content: '',
    username: 'user',
    token_name: 'token',
    model_name: 'deepseek-v4.1-flash',
    quota: 5000,
    prompt_tokens: promptTokens,
    completion_tokens: 47,
    use_time: 0,
    is_stream: false,
    channel: 1,
    channel_name: '',
    token_id: 1,
    group: 'default',
    ip: '',
    other: JSON.stringify(other),
    request_id: 'req-1',
    upstream_request_id: '',
  }
}

// 只渲染 Token 列，避免整张日志表的其它列把断言牵连进来。
function TokenCell(props: { other: LogOtherData; promptTokens?: number }) {
  const table = useReactTable({
    data: [makeLog(props.other, props.promptTokens)],
    columns: useCommonLogsColumns(true, false),
    getCoreRowModel: getCoreRowModel(),
  })
  const cell = table
    .getRowModel()
    .rows[0].getAllCells()
    .find((item) => item.column.id === 'prompt_tokens')
  if (!cell) throw new Error('The log must have a prompt_tokens column')
  return <>{flexRender(cell.column.columnDef.cell, cell.getContext())}</>
}

function renderTokenCell(other: LogOtherData, promptTokens?: number) {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <I18nextProvider i18n={i18n}>
        <TokenCell other={other} promptTokens={promptTokens} />
      </I18nextProvider>
    </QueryClientProvider>
  )
}

test('shows the cache hit rate under the token counts', () => {
  renderTokenCell({ cache_tokens: 152232 })
  expect(screen.getByText('Cache hit rate')).toBeVisible()
  expect(screen.getByText('98.3%')).toBeVisible()
})

test('shows total input tokens for Claude-style usage', () => {
  renderTokenCell({ claude: true, cache_tokens: 85888 }, 201)
  expect(screen.getByText('86,089 / 47')).toBeVisible()
  expect(screen.getByText('99.8%')).toBeVisible()
})

test('omits the cache hit rate when the request hit no cache', () => {
  renderTokenCell({})
  expect(screen.queryByText('Cache hit rate')).toBeNull()
})

test('colors a mid-range hit rate as a warning', () => {
  renderTokenCell({ cache_tokens: 600 }, 1000)
  // 文案渲染在 StatusBadge 内层的 span 上，配色在外层胶囊。
  expect(screen.getByText('60.0%').parentElement).toHaveClass('text-warning')
})

function ChannelCell(props: { other: LogOtherData; promptTokens?: number }) {
  const table = useReactTable({
    data: [makeLog(props.other, props.promptTokens)],
    columns: useCommonLogsColumns(true, false),
    getCoreRowModel: getCoreRowModel(),
  })
  const cell = table
    .getRowModel()
    .rows[0].getAllCells()
    .find((item) => item.column.id === 'channel')
  if (!cell) throw new Error('The log must have a channel column')
  return <>{flexRender(cell.column.columnDef.cell, cell.getContext())}</>
}

test('shows the per-request cache hit rate inside the channel affinity card', async () => {
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={new QueryClient()}>
      <I18nextProvider i18n={i18n}>
        <UsageLogsProvider>
          <ChannelCell
            other={{
              claude: true,
              cache_tokens: 85888,
              admin_info: {
                channel_affinity: {
                  rule_name: 'claude-session-rule',
                  using_group: 'vip',
                },
              },
            }}
            promptTokens={201}
          />
        </UsageLogsProvider>
      </I18nextProvider>
    </QueryClientProvider>
  )

  await user.hover(screen.getByText('#1'))
  expect(await screen.findByText('Channel Affinity')).toBeVisible()
  expect(
    screen.getByText(/Cache hit rate: 99\.8% \(85,888 \/ 86,089\)/)
  ).toBeVisible()
})
