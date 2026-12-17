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
import { describe, expect, it } from 'vitest'

import {
  HEADER_NAV_DEFAULT,
  parseHeaderNavModules,
  serializeHeaderNavModules,
} from '../config'

describe('顶部导航顶部搜索开关配置', () => {
  it('旧配置缺少 search 字段时默认启用顶部搜索', () => {
    expect(HEADER_NAV_DEFAULT.search).toBe(true)
    const parsed = parseHeaderNavModules(
      JSON.stringify({ home: true, docs: true, about: false })
    )
    expect(parsed.search).toBe(true)
    expect(JSON.parse(serializeHeaderNavModules(parsed)).search).toBe(true)
  })

  it('关闭顶部搜索后保存再解析仍然为关闭', () => {
    const parsed = parseHeaderNavModules(
      JSON.stringify({ docs: true, search: false })
    )
    expect(parsed.search).toBe(false)
    expect(JSON.parse(serializeHeaderNavModules(parsed)).search).toBe(false)
  })
})
