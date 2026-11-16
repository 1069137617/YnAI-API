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
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { SystemLogsPanel } from '../components/system-logs-panel'
import type { SystemLogLine } from '../types'

const stream = vi.hoisted(() => ({ lines: [] as SystemLogLine[] }))

vi.mock('../use-system-log-stream', () => ({
  useSystemLogStream: () => ({
    lines: stream.lines,
    status: 'live',
    node: 'node-test',
    version: 'v9.9.9-test',
    dropped: 0,
    clear: () => undefined,
    reconnect: () => undefined,
  }),
}))

function makeLines(from: number, count: number): SystemLogLine[] {
  return Array.from({ length: count }, (_, index) => ({
    seq: from + index,
    ts: '2026/11/16 - 10:00:00',
    level: 'INFO',
    message: `line ${from + index}`,
  }))
}

type ScrollMetrics = {
  scrollHeight: number
  clientHeight: number
  scrollTop: number
}

// jsdom 没有布局，滚动尺寸永远是 0；把这三个值换成可写的，面板的跟随逻辑
// 才能按真实浏览器里的距离跑起来。
function installScrollMetrics(element: HTMLElement, metrics: ScrollMetrics) {
  Object.defineProperty(element, 'clientHeight', {
    configurable: true,
    get: () => metrics.clientHeight,
  })
  Object.defineProperty(element, 'scrollHeight', {
    configurable: true,
    get: () => metrics.scrollHeight,
  })
  Object.defineProperty(element, 'scrollTop', {
    configurable: true,
    get: () => metrics.scrollTop,
    set: (value: number) => {
      metrics.scrollTop = value
    },
  })
  const scrollTo = vi.fn((options: ScrollToOptions) => {
    metrics.scrollTop = options.top ?? metrics.scrollTop
  })
  Object.defineProperty(element, 'scrollTo', {
    configurable: true,
    value: scrollTo,
  })
  return scrollTo
}

function mountPanel() {
  stream.lines = makeLines(1, 5)
  const view = render(<SystemLogsPanel />)
  const scroller = document.querySelector<HTMLElement>(
    '[data-slot="log-scroll"]'
  )
  if (!scroller) throw new Error('log scroller not rendered')
  const metrics: ScrollMetrics = {
    scrollHeight: 120,
    clientHeight: 400,
    scrollTop: 0,
  }
  const scrollTo = installScrollMetrics(scroller, metrics)
  const update = (lines: SystemLogLine[], scrollHeight: number) => {
    stream.lines = lines
    metrics.scrollHeight = scrollHeight
    view.rerender(<SystemLogsPanel />)
  }
  const append = (count: number, scrollHeight: number) => {
    update(makeLines(stream.lines.length + 1, count), scrollHeight)
  }
  return { scroller, metrics, scrollTo, append, update }
}

function mockMediaQuery(matches: boolean) {
  vi.spyOn(window, 'matchMedia').mockImplementation(
    (query: string) =>
      ({
        matches,
        media: query,
        onchange: null,
        addListener: () => undefined,
        removeListener: () => undefined,
        addEventListener: () => undefined,
        removeEventListener: () => undefined,
        dispatchEvent: () => false,
      }) as unknown as MediaQueryList
  )
}

beforeEach(() => {
  stream.lines = []
  // 测试环境默认声明"用户偏好减少动效"，这里先关掉，动画路径才有意义。
  mockMediaQuery(false)
})

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

it('slides the tail up smoothly instead of jumping to the bottom', () => {
  const { metrics, scrollTo, append } = mountPanel()

  // 内层内容还没撑满视口时没有可滚动的距离，这里只是确认不会报错。
  append(30, 600)
  expect(scrollTo).toHaveBeenCalledWith({ top: 200, behavior: 'smooth' })
  expect(metrics.scrollTop).toBe(200)

  append(31, 620)
  expect(scrollTo).toHaveBeenLastCalledWith({ top: 220, behavior: 'smooth' })
})

it('lands on the latest line without animation on the first batch', () => {
  stream.lines = []
  const view = render(<SystemLogsPanel />)
  const scroller = document.querySelector<HTMLElement>(
    '[data-slot="log-scroll"]'
  )
  if (!scroller) throw new Error('log scroller not rendered')
  const metrics: ScrollMetrics = {
    scrollHeight: 0,
    clientHeight: 400,
    scrollTop: 0,
  }
  const scrollTo = installScrollMetrics(scroller, metrics)

  stream.lines = makeLines(1, 40)
  metrics.scrollHeight = 800
  view.rerender(<SystemLogsPanel />)

  // 从空面板开始回放历史时不要从顶部滑下来。
  expect(scrollTo).toHaveBeenCalledWith({ top: 400, behavior: 'auto' })
})

it('jumps straight down when a burst cannot be read while scrolling', () => {
  const { scrollTo, append } = mountPanel()
  append(60, 1300)
  expect(scrollTo).toHaveBeenCalledWith({ top: 900, behavior: 'auto' })
})

it('lands without animation when the user prefers reduced motion', () => {
  mockMediaQuery(true)
  const { scrollTo, append } = mountPanel()
  append(30, 600)
  expect(scrollTo).toHaveBeenCalledWith({ top: 200, behavior: 'auto' })
})

it('stops following once the user scrolls up and offers a jump button', () => {
  const { scroller, metrics, scrollTo, append } = mountPanel()
  append(30, 600)
  // 贴底后浏览器会派发一次 scroll，先把"最后一次看到的位置"记下来。
  fireEvent.scroll(scroller)

  metrics.scrollTop = 100
  fireEvent.scroll(scroller)

  const jump = screen.getByRole('button', { name: 'Jump to latest' })
  scrollTo.mockClear()
  append(31, 620)
  expect(scrollTo).not.toHaveBeenCalled()

  fireEvent.click(jump)
  expect(scrollTo).toHaveBeenCalledWith({ top: 220, behavior: 'smooth' })
})

it('keeps following through the scroll events its own smooth scroll emits', () => {
  const { scroller, metrics, scrollTo, update } = mountPanel()
  update(makeLines(1, 40), 800)
  expect(scrollTo).toHaveBeenLastCalledWith({ top: 400, behavior: 'smooth' })
  fireEvent.scroll(scroller)

  // 平滑滚动只会把位置往前推；中途位置离开底部也仍然是跟随。
  metrics.scrollHeight = 1100
  metrics.scrollTop = 420
  fireEvent.scroll(scroller)
  metrics.scrollTop = 500
  fireEvent.scroll(scroller)

  expect(
    screen.queryByRole('button', { name: 'Jump to latest' })
  ).toBeNull()
})
