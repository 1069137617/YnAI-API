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
import { create } from 'zustand'
import { persist } from 'zustand/middleware'

import { readBootBrand } from '@/lib/brand-boot'
import { DEFAULT_SYSTEM_NAME, DEFAULT_LOGO } from '@/lib/constants'

export type CurrencyDisplayType = 'USD' | 'CNY' | 'TOKENS' | 'CUSTOM'

export interface CurrencyConfig {
  /** Whether to render quota values as currency instead of raw units */
  displayInCurrency: boolean
  /** Currency presentation strategy configured by the admin */
  quotaDisplayType: CurrencyDisplayType
  /** Number of quota units that equal one USD */
  quotaPerUnit: number
  /** Exchange rate from USD to the configured local currency */
  usdExchangeRate: number
  /** Custom currency symbol configured by the admin (used when type === CUSTOM) */
  customCurrencySymbol: string
  /** Exchange rate from USD to the custom currency (used when type === CUSTOM) */
  customCurrencyExchangeRate: number
}

export interface SystemConfig {
  systemName: string
  logo: string
  footerHtml?: string
  demoSiteEnabled?: boolean
  displayTokenStatEnabled?: boolean
  currency: CurrencyConfig
}

export const DEFAULT_CURRENCY_CONFIG: CurrencyConfig = {
  displayInCurrency: true,
  quotaDisplayType: 'USD',
  quotaPerUnit: 500000,
  usdExchangeRate: 1,
  customCurrencySymbol: '¤',
  customCurrencyExchangeRate: 1,
}

interface SystemConfigState {
  config: SystemConfig
  loading: boolean
  /**
   * 品牌是否已知。首次访问且页面没被服务端注入品牌时为 false，
   * 此时不要去画默认站点名和默认 logo，否则会先闪一下默认品牌。
   */
  brandReady: boolean
  loadedLogoUrl: string
  setConfig: (config: Partial<SystemConfig>) => void
  setLoadedLogoUrl: (url: string) => void
  setLoading: (loading: boolean) => void
}

/** 首屏品牌：服务端注入的优先，没有就用本地上次缓存的默认值。 */
const bootBrand = readBootBrand()

/**
 * System configuration store with automatic persistence
 * Manages system name, logo, footer HTML and loading states
 */
export const useSystemConfigStore = create<SystemConfigState>()(
  persist(
    (set) => ({
      config: {
        systemName: bootBrand?.systemName || DEFAULT_SYSTEM_NAME,
        logo: bootBrand?.logo || DEFAULT_LOGO,
        currency: { ...DEFAULT_CURRENCY_CONFIG },
      },
      // 首屏已有品牌就不必先画骨架，等状态接口回来只是刷新细节。
      loading: !bootBrand,
      brandReady: !!bootBrand,
      // 首屏 logo 还没预加载完，交给 useSystemConfig 的预加载落定。
      loadedLogoUrl: bootBrand ? '' : DEFAULT_LOGO,
      setConfig: (newConfig) =>
        set((state) => ({
          config: {
            ...state.config,
            ...newConfig,
            currency: {
              ...state.config.currency,
              ...(newConfig.currency ?? {}),
            },
          },
          brandReady: true,
        })),
      setLoadedLogoUrl: (url) => set({ loadedLogoUrl: url }),
      setLoading: (loading) => set({ loading }),
    }),
    {
      name: 'system-config-storage',
      partialize: (state) => ({
        config: state.config,
        loadedLogoUrl: state.loadedLogoUrl,
      }),
      // 服务端注入的品牌永远比本地缓存新：换 logo 之后刷新页面，
      // 首屏就该是新 logo，不能先画上次缓存的那张。
      merge: (persisted, current) => {
        const stored = persisted as
          | { config?: Partial<SystemConfig>; loadedLogoUrl?: string }
          | undefined
        const storedConfig = stored?.config
        const config: SystemConfig = {
          ...current.config,
          ...storedConfig,
          currency: { ...current.config.currency, ...storedConfig?.currency },
        }
        if (bootBrand?.systemName) config.systemName = bootBrand.systemName
        if (bootBrand?.logo) config.logo = bootBrand.logo
        const storedLogoUrl = stored?.loadedLogoUrl
        return {
          ...current,
          config,
          brandReady: current.brandReady || Boolean(storedConfig?.systemName),
          // 缓存里的 logo URL 与首屏品牌不一致时作废，重新预加载并刷新图标。
          loadedLogoUrl:
            bootBrand?.logo && bootBrand.logo !== storedLogoUrl
              ? ''
              : (storedLogoUrl ?? current.loadedLogoUrl),
        }
      },
    }
  )
)

// Selector helpers for convenience
export const getSystemName = () =>
  useSystemConfigStore.getState().config.systemName

export const getLogo = () => useSystemConfigStore.getState().config.logo

export const getFooterHtml = () =>
  useSystemConfigStore.getState().config.footerHtml
