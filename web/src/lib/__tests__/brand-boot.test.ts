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
import { afterEach, expect, it } from 'vitest'

import { applyBootBrandToDom, readBootBrand } from '@/lib/brand-boot'

afterEach(() => {
  delete window.__YNAI_BRAND__
  document.title = ''
  document.head.innerHTML = ''
})

it('页面被服务端注入品牌时读出站点名与 logo', () => {
  window.__YNAI_BRAND__ = {
    systemName: ' YnAI API ',
    logo: 'https://cdn.example/logo.svg',
  }

  expect(readBootBrand()).toEqual({
    systemName: 'YnAI API',
    logo: 'https://cdn.example/logo.svg',
  })
})

it('没有注入或注入内容为空时返回 null', () => {
  expect(readBootBrand()).toBeNull()

  window.__YNAI_BRAND__ = { systemName: '   ', logo: '' }

  expect(readBootBrand()).toBeNull()
})

it('应用品牌时写入标签页标题与 meta title', () => {
  const meta = document.createElement('meta')
  meta.setAttribute('name', 'title')
  document.head.appendChild(meta)

  applyBootBrandToDom({ systemName: 'YnAI API', logo: '' })

  expect(document.title).toBe('YnAI API')
  expect(meta.getAttribute('content')).toBe('YnAI API')
})

it('应用品牌时把 logo 换成页面图标', () => {
  applyBootBrandToDom({ systemName: '', logo: '/ynai-logo.svg' })

  expect(
    document.querySelector('link[rel~="icon"]')?.getAttribute('href')
  ).toBe('/ynai-logo.svg')
})
