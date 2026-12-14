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

/**
 * 首页的“线条流动”背景（流线 · Threads）。
 *
 * 实现方式：一个铺满容器的四边形，跑一段纯片元着色器：
 * 循环 40 条线，每条线用两层 Perlin 噪声做上下摆动，再按屏幕空间切出
 * 带模糊边缘的亮度，40 条 `1 - lineFn` 连乘 → 线叠在一起的地方自然更亮，
 * 形成“丝束”的观感。
 *
 * 纯环境动画：不响应鼠标、不响应点击，没有任何指针事件监听。
 *
 * 颜色不写死：在挂载时读宿主元素的 `color`（.ynl 作用域里就是 --ynl-ink），
 * 明暗主题切换后重取，所以浅色纸白底上是墨色线条、深色底上是浅色线条。
 */

const VERT = `
attribute vec2 position;
varying vec2 vUv;
void main() {
  vUv = position * 0.5 + 0.5;
  gl_Position = vec4(position, 0.0, 1.0);
}
`

const FRAG = `
precision highp float;

uniform float iTime;
uniform vec3 iResolution;
uniform vec3 uColor;
uniform float uAmplitude;
uniform float uDistance;

#define PI 3.1415926538

const int u_line_count = 40;
const float u_line_width = 7.0;
const float u_line_blur = 10.0;

float Perlin2D(vec2 P) {
    vec2 Pi = floor(P);
    vec4 Pf_Pfmin1 = P.xyxy - vec4(Pi, Pi + 1.0);
    vec4 Pt = vec4(Pi.xy, Pi.xy + 1.0);
    Pt = Pt - floor(Pt * (1.0 / 71.0)) * 71.0;
    Pt += vec2(26.0, 161.0).xyxy;
    Pt *= Pt;
    Pt = Pt.xzxz * Pt.yyww;
    vec4 hash_x = fract(Pt * (1.0 / 951.135664));
    vec4 hash_y = fract(Pt * (1.0 / 642.949883));
    vec4 grad_x = hash_x - 0.49999;
    vec4 grad_y = hash_y - 0.49999;
    vec4 grad_results = inversesqrt(grad_x * grad_x + grad_y * grad_y)
        * (grad_x * Pf_Pfmin1.xzxz + grad_y * Pf_Pfmin1.yyww);
    grad_results *= 1.4142135623730950;
    vec2 blend = Pf_Pfmin1.xy * Pf_Pfmin1.xy * Pf_Pfmin1.xy
               * (Pf_Pfmin1.xy * (Pf_Pfmin1.xy * 6.0 - 15.0) + 10.0);
    vec4 blend2 = vec4(blend, vec2(1.0 - blend));
    return dot(grad_results, blend2.zxzx * blend2.wwyy);
}

float pixel(float count, vec2 resolution) {
    return (1.0 / max(resolution.x, resolution.y)) * count;
}

float lineFn(vec2 st, float width, float perc, float offset, float time, float amplitude, float distance) {
    float split_offset = (perc * 0.4);
    float split_point = 0.1 + split_offset;

    float amplitude_normal = smoothstep(split_point, 0.7, st.x);
    float amplitude_strength = 0.5;
    float finalAmplitude = amplitude_normal * amplitude_strength * amplitude;

    float time_scaled = time / 10.0;
    float blur = smoothstep(split_point, split_point + 0.05, st.x) * perc;

    float xnoise = mix(
        Perlin2D(vec2(time_scaled, st.x + perc) * 2.5),
        Perlin2D(vec2(time_scaled, st.x + time_scaled) * 3.5) / 1.5,
        st.x * 0.3
    );

    float y = 0.5 + (perc - 0.5) * distance + xnoise / 2.0 * finalAmplitude;

    float line_start = smoothstep(
        y + (width / 2.0) + (u_line_blur * pixel(1.0, iResolution.xy) * blur),
        y,
        st.y
    );

    float line_end = smoothstep(
        y,
        y - (width / 2.0) - (u_line_blur * pixel(1.0, iResolution.xy) * blur),
        st.y
    );

    return clamp(
        (line_start - line_end) * (1.0 - smoothstep(0.0, 1.0, pow(perc, 0.3))),
        0.0,
        1.0
    );
}

void mainImage(out vec4 fragColor, in vec2 fragCoord) {
    vec2 uv = fragCoord / iResolution.xy;

    float line_strength = 1.0;
    for (int i = 0; i < u_line_count; i++) {
        float p = float(i) / float(u_line_count);
        line_strength *= (1.0 - lineFn(
            uv,
            u_line_width * pixel(1.0, iResolution.xy) * (1.0 - p),
            p,
            (PI * 1.0) * p,
            iTime,
            uAmplitude,
            uDistance
        ));
    }

    float colorVal = clamp(1.0 - line_strength, 0.0, 1.0);
    fragColor = vec4(uColor * colorVal, colorVal);
}

void main() {
    mainImage(gl_FragColor, gl_FragCoord.xy);
}
`

interface ThreadsBackdropProps {
  className?: string
}

/** 从宿主元素读到当前文字色，作为线条颜色（明暗主题自适应）。 */
function readInkColor(host: HTMLElement): [number, number, number] {
  const raw = getComputedStyle(host).color
  const parts = raw.match(/[\d.]+/g)
  if (parts && parts.length >= 3) {
    return [
      Number(parts[0]) / 255,
      Number(parts[1]) / 255,
      Number(parts[2]) / 255,
    ]
  }
  return [0.5, 0.5, 0.5]
}

/**
 * 线条背景。容器本身就是画布宿主，样式（尺寸、蒙版、透明度）由 CSS 提供：
 * 见 landing.css 的 `.ynl-threads`。
 */
export function ThreadsBackdrop(props: ThreadsBackdropProps) {
  const hostRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const host = hostRef.current
    if (!host) return

    // 减少动态效果偏好：直接不上 canvas，回落到纯 CSS 的静态底纹
    const reduced = window.matchMedia('(prefers-reduced-motion: reduce)')
    if (reduced.matches) {
      host.dataset.renderer = 'static'
      return
    }

    const canvas = document.createElement('canvas')
    const gl = canvas.getContext('webgl', {
      alpha: true,
      antialias: false,
      depth: false,
      premultipliedAlpha: true,
    })
    if (!gl) {
      host.dataset.renderer = 'fallback'
      return
    }

    const compile = (type: number, src: string) => {
      const shader = gl.createShader(type)
      if (!shader) throw new Error('无法创建着色器')
      gl.shaderSource(shader, src)
      gl.compileShader(shader)
      return shader
    }

    const program = gl.createProgram()
    if (!program) return
    gl.attachShader(program, compile(gl.VERTEX_SHADER, VERT))
    gl.attachShader(program, compile(gl.FRAGMENT_SHADER, FRAG))
    gl.linkProgram(program)
    if (!gl.getProgramParameter(program, gl.LINK_STATUS)) {
      host.dataset.renderer = 'fallback'
      gl.getExtension('WEBGL_lose_context')?.loseContext()
      return
    }
    gl.useProgram(program)

    // 铺满裁剪空间的一个四边形
    const quad = new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1])
    const buffer = gl.createBuffer()
    gl.bindBuffer(gl.ARRAY_BUFFER, buffer)
    gl.bufferData(gl.ARRAY_BUFFER, quad, gl.STATIC_DRAW)
    const aPosition = gl.getAttribLocation(program, 'position')
    gl.enableVertexAttribArray(aPosition)
    gl.vertexAttribPointer(aPosition, 2, gl.FLOAT, false, 0, 0)

    const u = {
      time: gl.getUniformLocation(program, 'iTime'),
      resolution: gl.getUniformLocation(program, 'iResolution'),
      color: gl.getUniformLocation(program, 'uColor'),
      amplitude: gl.getUniformLocation(program, 'uAmplitude'),
      distance: gl.getUniformLocation(program, 'uDistance'),
    }

    // 参数与原特调一致：起伏幅度 1.65、40 条线的铺开距离 0.32
    gl.uniform1f(u.amplitude, 1.65)
    gl.uniform1f(u.distance, 0.32)

    let ink = readInkColor(host)
    gl.uniform3fv(u.color, ink)

    const resize = () => {
      const width = Math.max(1, host.clientWidth)
      const height = Math.max(1, host.clientHeight)
      // 分辨率上限：dpr ≤ 1.5，且总像素不超过 1400 长边
      const dpr = Math.min(
        window.devicePixelRatio || 1,
        1.5,
        1400 / Math.max(width, height)
      )
      canvas.width = Math.round(width * dpr)
      canvas.height = Math.round(height * dpr)
      canvas.style.width = '100%'
      canvas.style.height = '100%'
      canvas.style.display = 'block'
      gl!.viewport(0, 0, canvas.width, canvas.height)
      gl!.uniform3f(
        u.resolution,
        canvas.width,
        canvas.height,
        canvas.width / canvas.height
      )
    }

    let raf = 0
    let last = 0
    let time = 0
    let visible = true

    const draw = () => {
      gl!.clearColor(0, 0, 0, 0)
      gl!.clear(gl!.COLOR_BUFFER_BIT)
      gl!.drawArrays(gl!.TRIANGLE_STRIP, 0, 4)
    }

    const frame = (now: number) => {
      raf = 0
      if (!visible || document.hidden) return
      const dt = last ? Math.min(now - last, 80) : 16
      last = now
      time += 0.00065 * dt // 每秒 0.65 个单位，和原特调同速
      gl!.uniform1f(u.time, time)
      draw()
      raf = requestAnimationFrame(frame)
    }

    const start = () => {
      const shouldRun = visible && !document.hidden
      host.dataset.motion = shouldRun ? 'running' : 'paused'
      if (shouldRun && !raf) {
        last = 0
        raf = requestAnimationFrame(frame)
      } else if (!shouldRun && raf) {
        cancelAnimationFrame(raf)
        raf = 0
        last = 0
      }
    }

    /* ---------- 主题切换时重取线条颜色（<html> 的 class 变化即换主题） ---------- */
    const syncInk = () => {
      const next = readInkColor(host)
      if (next[0] !== ink[0] || next[1] !== ink[1] || next[2] !== ink[2]) {
        ink = next
        gl!.uniform3fv(u.color, ink)
      }
    }

    const onContextLost = (event: Event) => {
      event.preventDefault()
      host.dataset.renderer = 'fallback'
      if (raf) cancelAnimationFrame(raf)
      raf = 0
    }

    const observer = new ResizeObserver(() => {
      resize()
      if (!raf) draw()
    })
    observer.observe(host)

    const intersection = new IntersectionObserver(
      (entries) => {
        visible = entries[0]?.isIntersecting ?? true
        start()
      },
      { rootMargin: '200px' }
    )
    intersection.observe(host)

    const mutation = new MutationObserver(() => {
      syncInk()
      if (!raf) draw()
    })
    mutation.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ['class', 'style'],
    })

    document.addEventListener('visibilitychange', start)
    canvas.addEventListener('webglcontextlost', onContextLost)
    reduced.addEventListener('change', start)

    host.appendChild(canvas)
    host.dataset.renderer = 'webgl'
    resize()
    syncInk()
    draw()
    start()

    // 兜底：定时补一次颜色同步，防止主题走 CSS 变量而不动 <html> 的 class
    const ticker = window.setInterval(syncInk, 2000)

    return () => {
      window.clearInterval(ticker)
      if (raf) cancelAnimationFrame(raf)
      observer.disconnect()
      intersection.disconnect()
      mutation.disconnect()
      document.removeEventListener('visibilitychange', start)
      reduced.removeEventListener('change', start)
      canvas.removeEventListener('webglcontextlost', onContextLost)
      gl.getExtension('WEBGL_lose_context')?.loseContext()
      canvas.remove()
    }
  }, [])

  return <div ref={hostRef} aria-hidden='true' className={props.className} />
}
