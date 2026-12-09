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
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Toaster } from 'sonner'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { WAF } from '..'
import {
  clearWafBans,
  clearWafRecords,
  fetchWafRecordBody,
  getWafHumanCheck,
  getWafOverview,
  getWafStats,
  listWafBans,
  listWafRecords,
  unbanWafIp,
  updateWafHumanCheck,
  updateWafSettings,
} from '../api'
import type {
  WAFBan,
  WAFHumanCheckOverview,
  WAFOverview,
  WAFRecord,
} from '../types'

vi.mock('@/features/waf/api', () => ({
  getWafOverview: vi.fn(),
  updateWafSettings: vi.fn(),
  listWafRecords: vi.fn(),
  getWafStats: vi.fn(),
  clearWafRecords: vi.fn(),
  listWafBans: vi.fn(),
  unbanWafIp: vi.fn(),
  clearWafBans: vi.fn(),
  getWafHumanCheck: vi.fn(),
  updateWafHumanCheck: vi.fn(),
  fetchWafRecordBody: vi.fn(),
  WAF_OVERVIEW_QUERY_KEY: ['waf', 'overview'],
  WAF_STATS_QUERY_KEY: ['waf', 'stats'],
  WAF_RECORDS_QUERY_KEY: ['waf', 'records'],
  WAF_HUMAN_CHECK_QUERY_KEY: ['waf', 'human-check'],
  WAF_BANS_QUERY_KEY: ['waf', 'bans'],
}))

const overview: WAFOverview = {
  enabled: false,
  mode: 'monitor',
  client_ip: '203.0.113.7',
  rules: {
    sql_injection: true,
    xss: true,
    path_traversal: true,
    command_injection: true,
    scanner_ua: true,
    probe_path: true,
    rate_limit: true,
    concurrency_limit: false,
    ip_blacklist: true,
  },
  ip_blacklist: ['10.0.0.0/8'],
  ip_whitelist: [],
  exclude_paths: ['/api/waf/'],
  body_exclude_paths: ['/v1/'],
  inspect_body: true,
  body_limit_kb: 64,
  capture_body: {
    enabled: true,
    max_kb: 8_192,
    max_total_mb: 1_024,
    retention_days: 7,
  },
  rate_limit: { enabled: true, count: 600, window_seconds: 60 },
  concurrency_limit: { enabled: false, count: 16 },
  auto_ban: {
    enabled: false,
    threshold: 20,
    window_seconds: 600,
    duration_seconds: 3_600,
    cc_duration_seconds: 600,
  },
  custom_rules: [
    {
      id: 'cr_1',
      name: 'Block SDK',
      enabled: true,
      action: 'block',
      match: 'all',
      methods: ['POST'],
      conditions: [{ field: 'path', operator: 'prefix', value: '/v1/chat' }],
    },
  ],
  retention_days: 7,
  max_records: 50_000,
  stats: {
    window_hours: 24,
    blocked: 3,
    monitored: 2,
    total: 5,
    by_rule: [{ rule_id: 'probe_path', blocked: 3, monitored: 2 }],
  },
  storage: { records_total: 5, oldest_created_at: 1_764_000_000 },
}

const record: WAFRecord = {
  id: 1,
  created_at: 1_764_000_000,
  ip: '1.2.3.4',
  method: 'GET',
  path: '/api/foo',
  query: 'a=1',
  body: '{"prompt":"union select"}',
  body_file: '',
  body_bytes: 0,
  body_truncated: false,
  rule_id: 'sql_injection',
  rule_name: 'SQL Injection',
  category: 'sqli',
  action: 'block',
  severity: 'high',
  status: 403,
  waf_status: 403,
  user_agent: 'sqlmap/1.7',
  request_id: 'req-1',
  matched: 'union select',
  host: 'ai.example.com',
}

const bannedIP: WAFBan = {
  ip: '5.6.7.8',
  since: 1_764_000_000,
  expires_at: 1_764_003_600,
  hits: 21,
  blocked: 143,
  last_rule_id: 'scanner_ua',
  last_path: '/wp-login.php',
  last_seen_at: 1_764_000_100,
}

const humanCheck: WAFHumanCheckOverview = {
  enabled: true,
  mode: 'monitor',
  difficulty: 3,
  challenge_ttl_seconds: 120,
  actions: {
    login: true,
    register: true,
    send_email: true,
    reset_password: true,
  },
  stats: {
    window_hours: 24,
    passed: 120,
    rejected: 7,
    observed: 7,
    by_action: [{ action: 'login', passed: 100, rejected: 3 }],
    by_reason: [{ reason: 'missing', count: 5 }],
    top_ips: [{ ip: '1.2.3.4', passed: 0, rejected: 4 }],
    started_at: 1_764_700_000,
  },
}

function renderPage() {
  const client = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  })
  render(
    <QueryClientProvider client={client}>
      <WAF />
      <Toaster />
    </QueryClientProvider>
  )
  return client
}

beforeEach(() => {
  vi.mocked(getWafOverview).mockResolvedValue(overview)
  vi.mocked(getWafStats).mockResolvedValue(overview.stats)
  vi.mocked(listWafRecords).mockResolvedValue({
    items: [],
    total: 0,
    page: 1,
    page_size: 20,
  })
  vi.mocked(updateWafSettings).mockResolvedValue({
    ...overview,
    enabled: true,
  })
  vi.mocked(clearWafRecords).mockResolvedValue(0)
  vi.mocked(listWafBans).mockResolvedValue({ items: [], total: 0 })
  vi.mocked(unbanWafIp).mockResolvedValue(true)
  vi.mocked(clearWafBans).mockResolvedValue(0)
  vi.mocked(getWafHumanCheck).mockResolvedValue(humanCheck)
  vi.mocked(updateWafHumanCheck).mockResolvedValue(humanCheck)
})

afterEach(() => {
  vi.clearAllMocks()
})

it('saves the complete configuration when the master switch is turned on', async () => {
  const client = renderPage()
  const toggle = await screen.findByRole('switch', {
    name: 'Enable WAF Protection',
  })
  expect(toggle).not.toBeChecked()
  expect(screen.getByText('203.0.113.7')).toBeVisible()

  await userEvent.click(toggle)

  await waitFor(() => expect(updateWafSettings).toHaveBeenCalledTimes(1))
  expect(vi.mocked(updateWafSettings).mock.calls[0][0]).toEqual({
    enabled: true,
    mode: 'monitor',
    rules: overview.rules,
    ip_blacklist: ['10.0.0.0/8'],
    ip_whitelist: [],
    exclude_paths: ['/api/waf/'],
    body_exclude_paths: ['/v1/'],
    inspect_body: true,
    body_limit_kb: 64,
    capture_body: {
      enabled: true,
      max_kb: 8_192,
      max_total_mb: 1_024,
      retention_days: 7,
    },
    rate_limit: { enabled: true, count: 600, window_seconds: 60 },
    concurrency_limit: { enabled: false, count: 16 },
    custom_rules: overview.custom_rules,
    auto_ban: {
      enabled: false,
      threshold: 20,
      window_seconds: 600,
      duration_seconds: 3_600,
      cc_duration_seconds: 600,
    },
    retention_days: 7,
    max_records: 50_000,
  })
  await waitFor(() =>
    expect(
      screen.getByRole('switch', { name: 'Enable WAF Protection' })
    ).toBeChecked()
  )
  client.clear()
})

it('rolls the master switch back and reports the failure when saving fails', async () => {
  vi.mocked(updateWafSettings).mockRejectedValue(
    new Error('WAF backend unavailable')
  )
  const client = renderPage()
  const toggle = await screen.findByRole('switch', {
    name: 'Enable WAF Protection',
  })

  await userEvent.click(toggle)

  await waitFor(() =>
    expect(screen.getByText('WAF backend unavailable')).toBeVisible()
  )
  expect(
    screen.getByRole('switch', { name: 'Enable WAF Protection' })
  ).not.toBeChecked()
  client.clear()
})

it('shows the empty record state and disables clearing', async () => {
  const client = renderPage()

  expect(await screen.findByText('No WAF records yet.')).toBeVisible()
  expect(screen.getByRole('button', { name: 'Clear records' })).toBeDisabled()
  client.clear()
})

it('opens the request details of a matched record', async () => {
  vi.mocked(listWafRecords).mockResolvedValue({
    items: [record],
    total: 1,
    page: 1,
    page_size: 20,
  })
  const client = renderPage()

  await userEvent.click(await screen.findByRole('button', { name: 'Details' }))

  const dialog = await screen.findByRole('dialog')
  expect(within(dialog).getByText('Request details')).toBeVisible()
  expect(within(dialog).getByText('sqlmap/1.7')).toBeVisible()
  expect(within(dialog).getByText('ai.example.com')).toBeVisible()
  expect(within(dialog).getByText('{"prompt":"union select"}')).toBeVisible()
  expect(within(dialog).getByText('sqli')).toBeVisible()
  client.clear()
})

it('marks the body as not captured when the record has no captured body', async () => {
  vi.mocked(listWafRecords).mockResolvedValue({
    items: [{ ...record, id: 2, body: '' }],
    total: 1,
    page: 1,
    page_size: 20,
  })
  const client = renderPage()

  await userEvent.click(await screen.findByRole('button', { name: 'Details' }))

  const dialog = await screen.findByRole('dialog')
  expect(within(dialog).getByText('Not captured')).toBeVisible()
  client.clear()
})

it('loads the captured body file of a blocked request', async () => {
  vi.mocked(listWafRecords).mockResolvedValue({
    items: [
      {
        ...record,
        id: 3,
        body: '',
        body_file: '1764000000000000000-0001.body',
        body_bytes: 9_400,
        body_truncated: true,
      },
    ],
    total: 1,
    page: 1,
    page_size: 20,
  })
  vi.mocked(fetchWafRecordBody).mockResolvedValue({
    text: async () => '{"prompt":"full body"}',
  } as Blob)
  const client = renderPage()

  await userEvent.click(await screen.findByRole('button', { name: 'Details' }))

  const dialog = await screen.findByRole('dialog')
  expect(within(dialog).getByText('9.4 KB')).toBeVisible()
  expect(within(dialog).getByText('Truncated at the limit')).toBeVisible()

  await userEvent.click(
    within(dialog).getByRole('button', { name: 'View full body' })
  )

  await waitFor(() => expect(fetchWafRecordBody).toHaveBeenCalledWith(3, false))
  expect(within(dialog).getByText('{"prompt":"full body"}')).toBeVisible()
  client.clear()
})

it('clears every record after the confirmation', async () => {
  vi.mocked(listWafRecords).mockResolvedValue({
    items: [record],
    total: 1,
    page: 1,
    page_size: 20,
  })
  vi.mocked(clearWafRecords).mockResolvedValue(1)
  const client = renderPage()

  await userEvent.click(
    await screen.findByRole('button', { name: 'Clear records' })
  )
  const dialog = screen.getByRole('alertdialog')
  expect(clearWafRecords).not.toHaveBeenCalled()
  await userEvent.click(within(dialog).getByRole('button', { name: 'Delete' }))

  await waitFor(() => expect(clearWafRecords).toHaveBeenCalledTimes(1))
  expect(await screen.findByText('Deleted 1 WAF records.')).toBeVisible()
  await waitFor(() =>
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  )
  client.clear()
})

it('shows the records error state and retries the query', async () => {
  vi.mocked(listWafRecords).mockRejectedValueOnce(new Error('records down'))
  const client = renderPage()

  expect(
    await screen.findByText('WAF records could not be loaded.')
  ).toBeVisible()
  await userEvent.click(screen.getByRole('button', { name: 'Retry' }))
  await waitFor(() => expect(listWafRecords).toHaveBeenCalledTimes(2))
  expect(await screen.findByText('No WAF records yet.')).toBeVisible()
  client.clear()
})

it('keeps a retry action when the overview fails to load', async () => {
  vi.mocked(getWafOverview).mockRejectedValue(new Error('overview down'))
  const client = renderPage()

  expect(
    await screen.findByText('WAF settings could not be loaded.')
  ).toBeVisible()
  expect(screen.getByText('overview down')).toBeVisible()
  await userEvent.click(screen.getByRole('button', { name: 'Retry' }))
  await waitFor(() => expect(getWafOverview).toHaveBeenCalledTimes(2))
  client.clear()
})

it('saves the whole human check configuration and reports success', async () => {
  const client = renderPage()
  const toggle = await screen.findByRole('switch', {
    name: 'Enable human check',
  })
  expect(toggle).toBeChecked()

  await userEvent.click(toggle)
  const card = toggle.closest('[data-slot="card"]')
  if (!card) throw new Error('human check card not found')
  await userEvent.click(
    within(card as HTMLElement).getByRole('button', { name: 'Save' })
  )

  await waitFor(() => expect(updateWafHumanCheck).toHaveBeenCalledTimes(1))
  expect(vi.mocked(updateWafHumanCheck).mock.calls[0][0]).toEqual({
    enabled: false,
    mode: 'monitor',
    difficulty: 3,
    challenge_ttl_seconds: 120,
    actions: {
      login: true,
      register: true,
      send_email: true,
      reset_password: true,
    },
  })
  expect(await screen.findByText('Human check settings saved')).toBeVisible()
  client.clear()
})

it('shows the empty human check statistics state', async () => {
  vi.mocked(getWafHumanCheck).mockResolvedValue({
    ...humanCheck,
    stats: {
      window_hours: 24,
      passed: 0,
      rejected: 0,
      observed: 0,
      by_action: [],
      by_reason: [],
      top_ips: [],
      started_at: 1_764_700_000,
    },
  })
  const client = renderPage()

  expect(await screen.findByText('No human check data yet.')).toBeVisible()
  expect(screen.queryByText('Pass rate')).toBeNull()
  client.clear()
})

it('lists banned IPs and unbans one of them', async () => {
  vi.mocked(listWafBans).mockResolvedValue({ items: [bannedIP], total: 1 })
  const client = renderPage()

  expect(await screen.findByText('5.6.7.8')).toBeVisible()
  expect(screen.getByText('/wp-login.php')).toBeVisible()

  await userEvent.click(screen.getByRole('button', { name: 'Unban' }))

  await waitFor(() => expect(unbanWafIp).toHaveBeenCalledTimes(1))
  expect(vi.mocked(unbanWafIp).mock.calls[0][0]).toBe('5.6.7.8')
  expect(await screen.findByText('IP unbanned')).toBeVisible()
  client.clear()
})

it('shows the empty auto ban state when nobody is banned', async () => {
  const client = renderPage()

  expect(await screen.findByText('No IP is banned right now.')).toBeVisible()
  expect(screen.getByRole('button', { name: 'Clear bans' })).toBeDisabled()
  client.clear()
})

it('shows the CC ban duration from the overview and keeps edits in the field', async () => {
  const client = renderPage()
  const ccDuration = await screen.findByLabelText('CC ban duration')

  expect(ccDuration).toHaveValue(600)
  expect(
    screen.getByText(
      'Bans triggered by rate or concurrency limits use this duration; other rules use the ban duration above.'
    )
  ).toBeVisible()

  await userEvent.clear(ccDuration)
  await userEvent.type(ccDuration, '1200')
  expect(ccDuration).toHaveValue(1_200)
  client.clear()
})

it('shows the status a monitored request would get if it were blocked', async () => {
  vi.mocked(listWafRecords).mockResolvedValue({
    items: [
      { ...record, id: 3, action: 'monitor', status: 200, waf_status: 403 },
    ],
    total: 1,
    page: 1,
    page_size: 20,
  })
  const client = renderPage()

  await userEvent.click(await screen.findByRole('button', { name: 'Details' }))

  const dialog = await screen.findByRole('dialog')
  expect(within(dialog).getByText('Status if blocked')).toBeVisible()
  expect(within(dialog).getByText('200')).toBeVisible()
  expect(within(dialog).getByText('403')).toBeVisible()
  client.clear()
})
