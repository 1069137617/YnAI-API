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

import {
  MAX_RENDERED_LINES,
  RENDERED_LINES_SLACK,
  visibleLogWindow,
} from './log-window'
import type { SystemLogLine } from './types'

function makeLines(count: number): SystemLogLine[] {
  return Array.from({ length: count }, (_, index) => ({
    seq: index + 1,
    level: 'INFO',
    message: `line ${index + 1}`,
  }))
}

it('keeps every line while the backlog is inside the render budget', () => {
  const lines = makeLines(MAX_RENDERED_LINES + RENDERED_LINES_SLACK)
  expect(visibleLogWindow(lines, true)).toBe(lines)
})

it('trims in one batch back to the budget once the slack is used up', () => {
  const lines = makeLines(MAX_RENDERED_LINES + RENDERED_LINES_SLACK + 1)
  const visible = visibleLogWindow(lines, true)
  expect(visible).toHaveLength(MAX_RENDERED_LINES)
  // 顶部多让出缓冲那么多行，留下的仍然是最后 600 行。
  expect(visible[0].seq).toBe(RENDERED_LINES_SLACK + 2)
  expect(visible.at(-1)).toBe(lines.at(-1))
})

it('never trims while the user is reading history', () => {
  const lines = makeLines(2000)
  expect(visibleLogWindow(lines, false)).toBe(lines)
})
