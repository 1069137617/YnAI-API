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

import {
  findJSONObject,
  formatLatency,
  prettifyMessage,
  summarizeLogMessage,
} from './log-format'

const CONSUME_PARAMS = {
  channel_id: 28,
  prompt_tokens: 440621,
  completion_tokens: 1738,
  model_name: 'deepseek-v4.1-flash',
  token_name: 'Astrlink',
  quota: 3232,
  content: null,
  token_id: 203,
  use_time_seconds: 16,
  use_time_ms: 15650,
  cache_read_tokens: 440448,
  cache_input_tokens: 440621,
  is_stream: true,
  group: '活动国模',
  other: {
    admin_info: { request_path: '/v1/chat/completions' },
    usage_billing_path: 'upstream',
    frt: 4778,
    request_rules: [{ cond: 'hour("Asia/Shanghai") >= 9', matched: true }],
  },
}

const CONSUME_LINE = `record consume log: userId=6, params=${JSON.stringify(CONSUME_PARAMS)}`

describe('formatLatency', () => {
  test('keeps two or three significant digits', () => {
    expect(formatLatency('7.475583069s')).toBe('7.48s')
    expect(formatLatency('646.853µs')).toBe('647µs')
    expect(formatLatency('1.234ms')).toBe('1.23ms')
    expect(formatLatency('36.648231ms')).toBe('36.6ms')
    expect(formatLatency('0.00s')).toBe('0.00s')
  })

  test('passes through unknown formats', () => {
    expect(formatLatency('')).toBe('')
    expect(formatLatency('n/a')).toBe('n/a')
  })
})

describe('summarizeLogMessage', () => {
  test('condenses a consume log line to the fields ops actually read', () => {
    expect(summarizeLogMessage(CONSUME_LINE)).toBe(
      'record consume log: userId=6 · model=deepseek-v4.1-flash · prompt=440,621 · completion=1,738 · cache_read=440,448 · quota=3,232 · elapsed=15.65s · frt=4.78s · group=活动国模'
    )
  })

  test('leaves other log lines untouched', () => {
    const plain = 'GET /api/status'
    expect(summarizeLogMessage(plain)).toBe(plain)
  })

  test('falls back to the raw line when params is not JSON', () => {
    const raw = 'record consume log: userId=6, params=map[channel_id:28]'
    expect(summarizeLogMessage(raw)).toBe(raw)
  })

  test('omits fields that are missing', () => {
    const line =
      'record consume log: userId=9, params={"model_name":"gpt-4o","quota":12}'
    expect(summarizeLogMessage(line)).toBe(
      'record consume log: userId=9 · model=gpt-4o · quota=12'
    )
  })

  test('drops the negative frt sentinel', () => {
    const line =
      'record consume log: userId=9, params={"model_name":"gpt-4o","other":{"frt":-1000}}'
    expect(summarizeLogMessage(line)).toBe(
      'record consume log: userId=9 · model=gpt-4o'
    )
  })
})

describe('findJSONObject', () => {
  test('ignores braces inside strings', () => {
    const text = 'x {"a":"}{","b":{"c":1}} tail'
    const start = text.indexOf('{')
    expect(findJSONObject(text, start)).toBe('{"a":"}{","b":{"c":1}}')
  })

  test('returns null when the object never closes', () => {
    expect(findJSONObject('{"a":1', 0)).toBeNull()
  })
})

describe('prettifyMessage', () => {
  test('re-indents embedded JSON and keeps the prefix', () => {
    const pretty = prettifyMessage('params={"a":1}')
    expect(pretty).toBe('params={\n  "a": 1\n}')
  })

  test('returns the original text when there is no JSON', () => {
    expect(prettifyMessage('GET /api/status')).toBe('GET /api/status')
  })
})
