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
import { afterEach, expect, it, vi } from 'vitest'

import { DEFAULT_LOGO, DEFAULT_SYSTEM_NAME } from '@/lib/constants'

afterEach(() => {
  delete window.__YNAI_BRAND__
  window.localStorage.clear()
  vi.resetModules()
})

it('首屏注入了品牌时 store 直接以注入值为初始值', async () => {
  window.__YNAI_BRAND__ = {
    systemName: 'YnAI API',
    logo: 'https://cdn.example/logo.svg',
  }
  vi.resetModules()

  const { useSystemConfigStore } = await import('@/stores/system-config-store')
  const state = useSystemConfigStore.getState()

  expect(state.config.systemName).toBe('YnAI API')
  expect(state.config.logo).toBe('https://cdn.example/logo.svg')
  expect(state.brandReady).toBe(true)
  expect(state.loading).toBe(false)
})

it('没有首屏品牌也没有本地缓存时标记品牌未知并保持加载中', async () => {
  vi.resetModules()

  const { useSystemConfigStore } = await import('@/stores/system-config-store')
  const state = useSystemConfigStore.getState()

  expect(state.brandReady).toBe(false)
  expect(state.loading).toBe(true)
  expect(state.config.systemName).toBe(DEFAULT_SYSTEM_NAME)
  expect(state.loadedLogoUrl).toBe(DEFAULT_LOGO)
})

it('服务端注入的品牌覆盖本地缓存里的旧站点名与旧 logo', async () => {
  window.localStorage.setItem(
    'system-config-storage',
    JSON.stringify({
      state: {
        config: {
          systemName: 'Old Name',
          logo: '/old-logo.png',
          currency: { quotaDisplayType: 'CNY' },
        },
        loadedLogoUrl: '/old-logo.png',
      },
      version: 0,
    })
  )
  window.__YNAI_BRAND__ = {
    systemName: 'YnAI API',
    logo: 'https://cdn.example/logo.svg',
  }
  vi.resetModules()

  const { useSystemConfigStore } = await import('@/stores/system-config-store')
  const state = useSystemConfigStore.getState()

  expect(state.config.systemName).toBe('YnAI API')
  expect(state.config.logo).toBe('https://cdn.example/logo.svg')
  // 缓存里的 logo 与首屏品牌不一致时作废，交给预加载重新落定。
  expect(state.loadedLogoUrl).toBe('')
  expect(state.config.currency.quotaDisplayType).toBe('CNY')
})
