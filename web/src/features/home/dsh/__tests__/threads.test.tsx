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
import { act, render } from '@testing-library/react'
import { expect, it, vi } from 'vitest'

import { ThreadsBackdrop } from '../threads'

it('系统运行时关闭减少动态效果且 WebGL 不可用时，回退到静态底纹', () => {
  const media = Object.assign(new EventTarget(), { matches: true })
  vi.spyOn(window, 'matchMedia').mockReturnValue(
    media as unknown as MediaQueryList
  )
  const getContext = vi
    .spyOn(HTMLCanvasElement.prototype, 'getContext')
    .mockReturnValue(null)
  const { container } = render(<ThreadsBackdrop />)
  const backdrop = container.firstElementChild

  expect(backdrop).toHaveAttribute('data-renderer', 'static')
  expect(getContext).not.toHaveBeenCalled()

  act(() => {
    media.matches = false
    media.dispatchEvent(new Event('change'))
  })

  expect(backdrop).toHaveAttribute('data-renderer', 'fallback')
  expect(container.querySelector('canvas')).toBeNull()
})
