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
import { describe, expect, test } from 'vitest'

import { getLogThroughput } from '../format'

describe('usage log throughput', () => {
  test('uses the generation window for a normal stream', () => {
    const tps = getLogThroughput(
      { use_time_ms: 5000, is_stream: true, completion_tokens: 400 },
      { frt: 1000 }
    )
    expect(tps).toBeCloseTo(100, 5)
  })

  test('falls back to the whole request when the stream is buffered', () => {
    // 首字和结束只差 10ms，生成窗口没有解码意义，用整段 3.4s 兜底。
    const tps = getLogThroughput(
      { use_time_ms: 3400, is_stream: true, completion_tokens: 103 },
      { frt: 3390 }
    )
    expect(tps).toBeCloseTo(103 / 3.4, 5)
  })

  test('uses the whole request for non-stream calls', () => {
    const tps = getLogThroughput(
      { use_time_ms: 2000, is_stream: false, completion_tokens: 100 },
      { frt: 1900 }
    )
    expect(tps).toBeCloseTo(50, 5)
  })

  test('falls back to second-resolution use_time for old logs', () => {
    const tps = getLogThroughput(
      { use_time: 4, is_stream: true, completion_tokens: 120 },
      { frt: 3950 }
    )
    expect(tps).toBeCloseTo(30, 5)
  })

  test('returns null when there are no output tokens or no duration', () => {
    expect(
      getLogThroughput({ use_time_ms: 3000, completion_tokens: 0 }, null)
    ).toBeNull()
    expect(getLogThroughput({ completion_tokens: 10 }, null)).toBeNull()
  })
})
