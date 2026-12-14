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
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it, vi } from 'vitest'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { RatioSettingsCard } from '../ratio-settings-card'

const { renameGroupMock, updateOptionMock } = vi.hoisted(() => ({
  renameGroupMock: vi.fn(),
  updateOptionMock: vi.fn(),
}))

vi.mock('../../api', () => ({
  renameGroup: renameGroupMock,
}))

vi.mock('../../hooks/use-update-option', () => ({
  useUpdateOption: () => ({ mutateAsync: updateOptionMock, isPending: false }),
}))

vi.mock('@/features/model-pricing/api', () => ({
  buildPricingChanges: () => [],
  useModelPricing: () => ({
    data: null,
    isError: false,
    error: null,
    refetch: vi.fn(),
  }),
  useSaveModelPricing: () => ({
    mutateAsync: vi.fn(),
    isPending: false,
    isError: false,
    reset: vi.fn(),
  }),
}))

const modelDefaults = {
  ModelPrice: '{}',
  ModelRatio: '{}',
  CacheRatio: '{}',
  CreateCacheRatio: '{}',
  CompletionRatio: '{}',
  ImageRatio: '{}',
  AudioRatio: '{}',
  AudioCompletionRatio: '{}',
  ExposeRatioEnabled: false,
  BillingMode: '{}',
  BillingExpr: '{}',
  PluginBillingExpr: '{}',
}

const groupDefaults = {
  GroupRatio: '{"default":1,"vip":0.8}',
  TopupGroupRatio: '{"vip":1.2}',
  UserUsableGroups: '{"default":"Standard","vip":"Premium"}',
  GroupGroupRatio: '{}',
  AutoGroups: '["default","vip"]',
  MaxTokenAutoGroups: 5,
  DefaultUseAutoGroup: false,
  GroupSpecialUsableGroup: '{}',
}

function Fixture() {
  const [actions, setActions] = useState<HTMLDivElement | null>(null)
  const [client] = useState(
    () =>
      new QueryClient({
        defaultOptions: { queries: { retry: false } },
      })
  )
  return (
    <QueryClientProvider client={client}>
      <SettingsPageProvider actionsContainer={actions}>
        <div ref={setActions} />
        <RatioSettingsCard
          modelDefaults={modelDefaults}
          groupDefaults={groupDefaults}
          toolPricesDefault='{}'
          visibleTabs={['groups']}
        />
      </SettingsPageProvider>
    </QueryClientProvider>
  )
}

function groupNameInput(value: string): HTMLInputElement {
  const inputs = screen.getAllByLabelText('Group name') as HTMLInputElement[]
  const input = inputs.find((candidate) => candidate.value === value)
  if (!input) throw new Error(`group name input ${value} not found`)
  return input
}

describe('group rename confirmation', () => {
  it('asks for confirmation before migrating data and saves the new group name', async () => {
    renameGroupMock.mockResolvedValue({ success: true, message: '' })
    updateOptionMock.mockResolvedValue({ success: true, message: '' })
    const user = userEvent.setup()
    render(<Fixture />)

    fireEvent.change(groupNameInput('vip'), {
      target: { value: 'vip-plus' },
    })
    await user.click(
      screen.getByRole('button', { name: 'Save group settings' })
    )

    const dialog = await screen.findByRole('alertdialog')
    expect(
      within(dialog).getByText('Rename group and migrate data')
    ).toBeInTheDocument()
    // 确认之前不能动服务端数据。
    expect(renameGroupMock).not.toHaveBeenCalled()

    await user.click(
      within(dialog).getByRole('button', { name: 'Rename and save' })
    )

    await waitFor(() => {
      expect(renameGroupMock).toHaveBeenCalledWith({
        from: 'vip',
        to: 'vip-plus',
      })
    })
    expect(renameGroupMock.mock.invocationCallOrder[0]).toBeLessThan(
      updateOptionMock.mock.invocationCallOrder[0]
    )

    const optionCalls = updateOptionMock.mock.calls.map(
      (call) => call[0] as { key: string; value: string }
    )
    const groupRatio = optionCalls.find((call) => call.key === 'GroupRatio')
    expect(groupRatio?.value).toContain('"vip-plus"')
    expect(groupRatio?.value).not.toContain('"vip"')
    const autoGroups = optionCalls.find((call) => call.key === 'AutoGroups')
    expect(JSON.parse(autoGroups?.value ?? '[]')).toEqual([
      'default',
      'vip-plus',
    ])
  })

  it('saves without migrating when a brand new group is added', async () => {
    renameGroupMock.mockReset()
    updateOptionMock.mockReset()
    updateOptionMock.mockResolvedValue({ success: true, message: '' })
    const user = userEvent.setup()
    render(<Fixture />)

    await user.click(screen.getByRole('button', { name: 'Add group' }))
    await user.click(
      screen.getByRole('button', { name: 'Save group settings' })
    )

    await waitFor(() => {
      expect(updateOptionMock).toHaveBeenCalled()
    })
    expect(renameGroupMock).not.toHaveBeenCalled()
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  })
})
