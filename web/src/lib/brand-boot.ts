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
import { applyFaviconToDom } from '@/lib/dom-utils'

/**
 * 服务端注入到首页 <head> 的品牌快照。
 *
 * 由 middleware/frontend_static.go 的 injectIndexBrand 写进 index.html，
 * 在本模块被导入前就已执行，所以 store 的初始值可以直接用真实品牌，
 * 不必先画默认站点名和默认 logo 等 /api/status 回来。
 */
export interface BootBrand {
  systemName: string
  logo: string
}

declare global {
  interface Window {
    __YNAI_BRAND__?: Partial<BootBrand>
  }
}

/** 读取首屏品牌；开发环境或页面未经服务端注入时返回 null。 */
export function readBootBrand(): BootBrand | null {
  if (typeof window === 'undefined') return null
  const raw = window.__YNAI_BRAND__
  if (!raw) return null
  const systemName =
    typeof raw.systemName === 'string' ? raw.systemName.trim() : ''
  const logo = typeof raw.logo === 'string' ? raw.logo.trim() : ''
  if (!systemName && !logo) return null
  return { systemName, logo }
}

/** 把站点名写到标签页标题与 meta title 上，可在 React 挂载前执行。 */
export function applySystemNameToDom(name: string): void {
  if (typeof document === 'undefined' || !name) return
  document.title = name
  const metaTitle =
    document.querySelector<HTMLMetaElement>('meta[name="title"]')
  if (metaTitle) metaTitle.setAttribute('content', name)
}

/** 把首屏品牌写到标题与图标上。 */
export function applyBootBrandToDom(brand: BootBrand): void {
  if (brand.systemName) applySystemNameToDom(brand.systemName)
  if (brand.logo) applyFaviconToDom(brand.logo)
}
