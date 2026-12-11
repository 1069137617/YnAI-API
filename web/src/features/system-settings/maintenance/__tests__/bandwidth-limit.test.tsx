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
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { beforeEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { PerformanceSection } from '../performance-section'

const defaultValues = {
  'performance_setting.disk_cache_enabled': false,
  'performance_setting.disk_cache_threshold_mb': 10,
  'performance_setting.disk_cache_max_size_mb': 1024,
  'performance_setting.disk_cache_path': '',
  'performance_setting.monitor_enabled': false,
  'performance_setting.monitor_cpu_threshold': 90,
  'performance_setting.monitor_memory_threshold': 90,
  'performance_setting.monitor_disk_threshold': 95,
  'performance_setting.bandwidth_limit_enabled': false,
  'performance_setting.bandwidth_limit_up_mbps': 10,
  'performance_setting.bandwidth_limit_down_mbps': 50,
}

function Fixture() {
  const [container, setContainer] = useState<HTMLDivElement | null>(null)
  return (
    <>
      <div ref={setContainer} />
      <SettingsPageProvider actionsContainer={container}>
        <PerformanceSection defaultValues={defaultValues} />
      </SettingsPageProvider>
    </>
  )
}

async function renderSection() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <Fixture />
    </QueryClientProvider>
  )
  return screen.findByRole('spinbutton', {
    name: 'Max Upload Rate (Mbps)',
  })
}

beforeEach(() => {
  vi.restoreAllMocks()
  vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: {
      success: true,
      data:
        url === '/api/performance/stats'
          ? { config: { is_running_in_container: true } }
          : null,
    },
  }))
  vi.spyOn(api, 'put').mockResolvedValue({ data: { success: true } })
})

test('bandwidth inputs stay disabled until the limit switch is on', async () => {
  const upInput = await renderSection()
  const downInput = screen.getByRole('spinbutton', {
    name: 'Max Download Rate (Mbps)',
  })

  expect(upInput).toBeDisabled()
  expect(downInput).toBeDisabled()

  await userEvent.click(
    screen.getByRole('switch', { name: 'Enable Bandwidth Limit' })
  )

  expect(upInput).toBeEnabled()
  expect(downInput).toBeEnabled()
})

test('saving writes the switch and both rate limits as separate options', async () => {
  const upInput = await renderSection()
  await userEvent.click(
    screen.getByRole('switch', { name: 'Enable Bandwidth Limit' })
  )
  fireEvent.change(upInput, { target: { value: '25' } })
  await userEvent.click(screen.getByRole('button', { name: 'Save Changes' }))

  await waitFor(() => {
    expect(api.put).toHaveBeenCalledWith(
      '/api/option/',
      expect.objectContaining({
        key: 'performance_setting.bandwidth_limit_up_mbps',
        value: 25,
      })
    )
  })
  expect(api.put).toHaveBeenCalledWith(
    '/api/option/',
    expect.objectContaining({
      key: 'performance_setting.bandwidth_limit_enabled',
      value: true,
    })
  )
})