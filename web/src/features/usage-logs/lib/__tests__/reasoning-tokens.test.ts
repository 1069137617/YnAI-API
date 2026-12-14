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

import { getLogReasoningTokenStat } from '../format'

describe('log reasoning tokens', () => {
  test('uses the upstream reported count as the exact value', () => {
    expect(getLogReasoningTokenStat({ reasoning_tokens: 61 })).toEqual({
      tokens: 61,
      estimated: false,
    })
  })

  test('falls back to the gateway estimate when upstream reported no count', () => {
    expect(getLogReasoningTokenStat({ reasoning_tokens_local: 128 })).toEqual({
      tokens: 128,
      estimated: true,
    })
  })

  test('prefers the upstream count over a local estimate', () => {
    expect(
      getLogReasoningTokenStat({
        reasoning_tokens: 40,
        reasoning_tokens_local: 999,
      })
    ).toEqual({ tokens: 40, estimated: false })
  })

  test('returns null when the request has no reasoning evidence', () => {
    expect(getLogReasoningTokenStat(undefined)).toBeNull()
    expect(getLogReasoningTokenStat(null)).toBeNull()
    expect(getLogReasoningTokenStat({})).toBeNull()
    expect(
      getLogReasoningTokenStat({
        reasoning_tokens: 0,
        reasoning_tokens_local: 0,
      })
    ).toBeNull()
  })
})
