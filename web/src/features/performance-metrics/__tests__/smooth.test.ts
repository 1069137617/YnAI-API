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
import { expect, it } from 'vitest'

import { movingAverage } from '../lib/smooth'

it('averages each point with its neighbours and keeps the series length', () => {
  expect(movingAverage([3, 6, 3, 6, 3], 3)).toEqual([4.5, 4, 5, 4, 4.5])
})

it('averages only the available neighbours at the first and last point', () => {
  // 端点没有补齐值，也不复制端点：只对真实邻居取平均。
  expect(movingAverage([9, 0, 0], 3)).toEqual([4.5, 3, 0])
})

it('skips missing hours instead of counting them as zero', () => {
  expect(movingAverage([4, Number.NaN, 8], 3)).toEqual([4, 6, 8])
})

it('keeps a gap visible when the whole window is missing', () => {
  const values = [Number.NaN, Number.NaN, 5]
  expect(movingAverage(values, 3)[0]).toBeNaN()
  expect(movingAverage(values, 3)[2]).toBe(5)
})

it('returns a copy unchanged when the window is one point', () => {
  const values = [1, 2, 3]
  const result = movingAverage(values, 1)
  expect(result).toEqual(values)
  expect(result).not.toBe(values)
})
