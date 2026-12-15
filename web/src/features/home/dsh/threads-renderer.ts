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
const LINE_COUNT = 40
const SEGMENTS = 192

const VERTEX_SHADER = `
attribute vec3 aSample;
uniform float uTime;
uniform float uLinePixel;
varying mediump vec2 vLine;

float perlin(vec2 p) {
    vec2 cell = floor(p);
    vec4 delta = p.xyxy - vec4(cell, cell + 1.0);
    vec4 hash = vec4(cell, cell + 1.0);
    hash -= floor(hash * (1.0 / 71.0)) * 71.0;
    hash += vec2(26.0, 161.0).xyxy;
    hash *= hash;
    hash = hash.xzxz * hash.yyww;
    vec4 gx = fract(hash * (1.0 / 951.135664)) - 0.49999;
    vec4 gy = fract(hash * (1.0 / 642.949883)) - 0.49999;
    vec4 gradients = inversesqrt(gx * gx + gy * gy)
        * (gx * delta.xzxz + gy * delta.yyww) * 1.4142135623730950;
    vec2 f = delta.xy;
    vec2 blend = f * f * f * (f * (f * 6.0 - 15.0) + 10.0);
    vec4 weights = vec4(blend, 1.0 - blend);
    return dot(gradients, weights.zxzx * weights.wwyy);
}

void main() {
    float x = aSample.x;
    float p = aSample.y;
    float edge = aSample.z;
    float split = 0.1 + p * 0.4;
    float amplitude = smoothstep(split, 0.7, x) * 0.825;
    float blur = smoothstep(split, split + 0.05, x) * p;
    float t = uTime / 10.0;
    float noise = mix(
        perlin(vec2(t, x + p) * 2.5),
        perlin(vec2(t, x + t) * 3.5) / 1.5,
        x * 0.3
    );
    float y = 0.5 + (p - 0.5) * 0.32 + noise * 0.5 * amplitude;
    float radius = (3.5 * (1.0 - p) + 10.0 * blur) * uLinePixel;
    gl_Position = vec4(vec2(x, y + radius * edge) * 2.0 - 1.0, 0.0, 1.0);
    vLine = vec2(edge, 1.0 - smoothstep(0.0, 1.0, pow(p, 0.3)));
}
`

const FRAGMENT_SHADER = `
precision mediump float;
uniform vec3 uColor;
varying mediump vec2 vLine;

void main() {
    float alpha = (1.0 - smoothstep(0.0, 1.0, abs(vLine.x))) * vLine.y;
    gl_FragColor = vec4(uColor * alpha, alpha);
}
`

function createProgram(gl: WebGLRenderingContext): WebGLProgram | null {
  const vertex = gl.createShader(gl.VERTEX_SHADER)
  const fragment = gl.createShader(gl.FRAGMENT_SHADER)
  const program = gl.createProgram()
  if (vertex && fragment && program) {
    gl.shaderSource(vertex, VERTEX_SHADER)
    gl.shaderSource(fragment, FRAGMENT_SHADER)
    gl.compileShader(vertex)
    gl.compileShader(fragment)
    gl.attachShader(program, vertex)
    gl.attachShader(program, fragment)
    gl.linkProgram(program)
  }
  gl.deleteShader(vertex)
  gl.deleteShader(fragment)
  if (program && gl.getProgramParameter(program, gl.LINK_STATUS)) return program
  gl.deleteProgram(program)
  return null
}

interface ThreadsRenderer {
  resize: (width: number, height: number, dpr: number) => void
  setColor: (rgb: [number, number, number]) => void
  draw: (time: number) => void
  dispose: () => void
}

export function createThreadsRenderer(
  canvas: HTMLCanvasElement
): ThreadsRenderer | null {
  const gl = canvas.getContext('webgl', {
    alpha: true,
    antialias: false,
    depth: false,
    powerPreference: 'low-power',
    failIfMajorPerformanceCaveat: true,
  })
  if (!gl) return null

  const program = createProgram(gl)
  const buffer = gl.createBuffer()
  const dispose = () => {
    gl.deleteBuffer(buffer)
    gl.deleteProgram(program)
    gl.getExtension('WEBGL_lose_context')?.loseContext()
  }
  if (!program || !buffer) {
    dispose()
    return null
  }

  // 每条曲线由一条窄三角带组成；用零面积三角形连接，整帧只提交一次绘制。
  const vertices = new Float32Array(
    (LINE_COUNT * (SEGMENTS + 1) * 2 + (LINE_COUNT - 1) * 2) * 3
  )
  let offset = 0
  for (let line = 0; line < LINE_COUNT; line++) {
    const p = line / LINE_COUNT
    if (line !== 0) {
      vertices.copyWithin(offset, offset - 3, offset)
      offset += 3
      vertices.set([0, p, -1], offset)
      offset += 3
    }
    for (let i = 0; i <= SEGMENTS; i++) {
      const x = i / SEGMENTS
      vertices.set([x, p, -1, x, p, 1], offset)
      offset += 6
    }
  }

  gl.useProgram(program)
  gl.bindBuffer(gl.ARRAY_BUFFER, buffer)
  gl.bufferData(gl.ARRAY_BUFFER, vertices, gl.STATIC_DRAW)
  const sample = gl.getAttribLocation(program, 'aSample')
  gl.enableVertexAttribArray(sample)
  gl.vertexAttribPointer(sample, 3, gl.FLOAT, false, 0, 0)

  const time = gl.getUniformLocation(program, 'uTime')
  const linePixel = gl.getUniformLocation(program, 'uLinePixel')
  const color = gl.getUniformLocation(program, 'uColor')
  gl.enable(gl.BLEND)
  // 预乘 Alpha 叠加等价于旧版的 1 - ∏(1 - alpha)，丝束相叠时自然变亮。
  gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA)

  return {
    resize(width, height, dpr) {
      const longest = Math.max(width, height)
      const scale = Math.min(
        dpr,
        1,
        1400 / longest,
        Math.sqrt(900_000 / (width * height))
      )
      const w = Math.max(1, Math.floor(width * scale))
      const h = Math.max(1, Math.floor(height * scale))
      if (canvas.width !== w) canvas.width = w
      if (canvas.height !== h) canvas.height = h
      gl.viewport(0, 0, w, h)
      // 线宽沿用旧版的参考分辨率，不随实际画布降采样一起变粗。
      gl.uniform1f(linePixel, 1 / Math.min(longest * Math.min(dpr, 1.5), 1400))
    },
    setColor(rgb) {
      gl.uniform3fv(color, rgb)
    },
    draw(seconds) {
      gl.uniform1f(time, seconds * 0.65)
      gl.clear(gl.COLOR_BUFFER_BIT)
      gl.drawArrays(gl.TRIANGLE_STRIP, 0, vertices.length / 3)
    },
    dispose,
  }
}
