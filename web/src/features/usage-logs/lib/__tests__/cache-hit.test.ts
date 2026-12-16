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
  formatCacheHitRate,
  getCacheHitRateVariant,
  getLogCacheHitStat,
  getLogInputTokens,
} from '../format'

describe('log cache hit rate', () => {
  test('uses prompt tokens as total input for OpenAI-style usage', () => {
    expect(
      getLogInputTokens({ prompt_tokens: 154934 }, { cache_tokens: 152232 })
    ).toBe(154934)
  })

  test('adds cache reads and writes back to total input for Claude-style usage', () => {
    expect(
      getLogInputTokens(
        { prompt_tokens: 201 },
        { claude: true, cache_tokens: 85888 }
      )
    ).toBe(86089)
    expect(
      getLogInputTokens(
        { prompt_tokens: 200 },
        { claude: true, cache_creation_tokens: 100 }
      )
    ).toBe(300)
  })

  test('uses prompt tokens as the total input for OpenAI-style usage', () => {
    const stat = getLogCacheHitStat(
      { prompt_tokens: 154934 },
      { cache_tokens: 152232 }
    )
    expect(stat?.hitTokens).toBe(152232)
    expect(stat?.inputTokens).toBe(154934)
    expect(stat?.hitRate).toBeCloseTo((152232 / 154934) * 100, 10)
    expect(formatCacheHitRate(stat?.hitRate ?? 0)).toBe('98.3%')
  })

  test('adds cache read and write back to the input for Claude-style usage', () => {
    // Claude 语义下 prompt_tokens 不含缓存读写，总输入要加回命中与写入部分。
    const stat = getLogCacheHitStat(
      { prompt_tokens: 200 },
      { claude: true, cache_tokens: 800, cache_creation_tokens: 100 }
    )
    expect(stat?.inputTokens).toBe(1100)
    expect(formatCacheHitRate(stat?.hitRate ?? 0)).toBe('72.7%')
  })

  test('returns null when the request hit no cache', () => {
    expect(getLogCacheHitStat({ prompt_tokens: 1000 }, {})).toBeNull()
    expect(getLogCacheHitStat({ prompt_tokens: 1000 }, null)).toBeNull()
    expect(
      getLogCacheHitStat({ prompt_tokens: 0 }, { cache_tokens: 0 })
    ).toBeNull()
  })

  test('caps a reported hit count that exceeds the total input', () => {
    const stat = getLogCacheHitStat(
      { prompt_tokens: 100 },
      { cache_tokens: 500 }
    )
    expect(stat?.hitTokens).toBe(100)
    expect(stat?.inputTokens).toBe(100)
    // 全命中也只展示 99.9%，不出现 100%。
    expect(formatCacheHitRate(stat?.hitRate ?? 0)).toBe('99.9%')
  })

  test('formats rates with one decimal', () => {
    expect(formatCacheHitRate(98.2514)).toBe('98.3%')
    expect(formatCacheHitRate(72.7272)).toBe('72.7%')
    expect(formatCacheHitRate(Number.NaN)).toBe('-')
  })

  test('never shows 100% even when the raw rate rounds up to it', () => {
    expect(formatCacheHitRate(100)).toBe('99.9%')
    expect(formatCacheHitRate(99.99)).toBe('99.9%')
    expect(formatCacheHitRate(99.96)).toBe('99.9%')
    expect(formatCacheHitRate(99.9)).toBe('99.9%')
    expect(formatCacheHitRate(99.8)).toBe('99.8%')
  })

  test('maps rates to the color thresholds at 90% and 50%', () => {
    expect(getCacheHitRateVariant(100)).toBe('success')
    expect(getCacheHitRateVariant(90)).toBe('success')
    expect(getCacheHitRateVariant(89.9)).toBe('warning')
    expect(getCacheHitRateVariant(50)).toBe('warning')
    expect(getCacheHitRateVariant(49.9)).toBe('neutral')
    expect(getCacheHitRateVariant(0)).toBe('neutral')
  })
})
