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
import { useEffect, useRef } from 'react'

import { createThreadsRenderer } from './threads-renderer'

const FRAME_INTERVAL = 1000 / 30

interface ThreadsBackdropProps {
  className?: string
}

/** 从首页的文字色取样，让流线随明暗主题切换。 */
function readInkColor(host: HTMLElement): [number, number, number] {
  const parts = getComputedStyle(host).color.match(/[\d.]+/g)
  if (!parts || parts.length < 3) return [0.5, 0.5, 0.5]
  return [
    Number(parts[0]) / 255,
    Number(parts[1]) / 255,
    Number(parts[2]) / 255,
  ]
}

function mountThreads(host: HTMLDivElement): (() => void) | undefined {
  const canvas = document.createElement('canvas')
  const renderer = createThreadsRenderer(canvas)
  if (!renderer) {
    host.dataset.renderer = 'fallback'
    return
  }

  let raf: number | undefined
  let lastFrame: number | undefined
  let nextFrame = 0
  let time = 0
  let colorDirty = true
  let sizeDirty = true
  let dpr = 0
  let inView = typeof IntersectionObserver === 'undefined'

  const frame = (now: number) => {
    if (now + 0.5 >= nextFrame) {
      const nextDpr = window.devicePixelRatio || 1
      if (sizeDirty || nextDpr !== dpr) {
        dpr = nextDpr
        sizeDirty = false
        renderer.resize(
          Math.max(1, host.clientWidth),
          Math.max(1, host.clientHeight),
          dpr
        )
      }
      if (colorDirty) {
        colorDirty = false
        renderer.setColor(readInkColor(host))
      }

      if (lastFrame !== undefined) time += Math.min(now - lastFrame, 80) / 1000
      else nextFrame = now
      lastFrame = now
      // 保留节拍余量，避免在 60/120/144Hz 等屏幕上因为等待整帧而越跑越慢。
      nextFrame +=
        (1 + Math.floor((now + 0.5 - nextFrame) / FRAME_INTERVAL)) *
        FRAME_INTERVAL
      renderer.draw(time)
      if (host.dataset.renderer !== 'webgl') host.dataset.renderer = 'webgl'
    }
    raf = requestAnimationFrame(frame)
  }

  const syncMotion = () => {
    const running = inView && !document.hidden && host.contains(canvas)
    if (running && raf === undefined) {
      raf = requestAnimationFrame(frame)
    } else if (!running && raf !== undefined) {
      cancelAnimationFrame(raf)
      raf = undefined
      lastFrame = undefined
      nextFrame = 0
    }
  }

  const resize = new ResizeObserver(() => {
    sizeDirty = true
  })
  resize.observe(host)
  const theme = new MutationObserver(() => {
    colorDirty = true
  })
  theme.observe(document.documentElement, {
    attributes: true,
    attributeFilter: ['class', 'style'],
  })

  const intersection =
    typeof IntersectionObserver === 'undefined'
      ? undefined
      : new IntersectionObserver(([entry]) => {
          inView = entry.isIntersecting
          syncMotion()
        })
  // 固定定位的画布本身始终在视口里，观察承载它的首页正文才有意义。
  intersection?.observe(host.parentElement ?? host)

  const dispose = () => {
    if (!host.contains(canvas)) return
    canvas.removeEventListener('webglcontextlost', onContextLost)
    canvas.remove()
    syncMotion()
    resize.disconnect()
    theme.disconnect()
    intersection?.disconnect()
    document.removeEventListener('visibilitychange', syncMotion)
    renderer.dispose()
  }
  const onContextLost = () => {
    dispose()
    host.dataset.renderer = 'fallback'
  }

  canvas.addEventListener('webglcontextlost', onContextLost)
  document.addEventListener('visibilitychange', syncMotion)
  host.appendChild(canvas)
  syncMotion()
  return dispose
}

/** 固定铺满首页的装饰层；不处理任何用户输入。 */
export function ThreadsBackdrop(props: ThreadsBackdropProps) {
  const hostRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const host = hostRef.current
    if (!host) return

    const reduced = window.matchMedia('(prefers-reduced-motion: reduce)')
    let unmount: (() => void) | undefined
    const syncPreference = () => {
      unmount?.()
      host.dataset.renderer = 'static'
      unmount = reduced.matches ? undefined : mountThreads(host)
    }

    syncPreference()
    reduced.addEventListener('change', syncPreference)
    return () => {
      reduced.removeEventListener('change', syncPreference)
      unmount?.()
    }
  }, [])

  return <div ref={hostRef} aria-hidden='true' className={props.className} />
}
