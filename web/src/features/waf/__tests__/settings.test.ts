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
  clampWafNumber,
  countEnabledRules,
  describeCondition,
  describeCustomRule,
  describeRuleConditions,
  isWafNumbersValid,
  normalizeCustomRule,
  parseWafMethods,
  splitWafLines,
  toWafPayload,
  toWafRecordQuery,
  toWafSettings,
} from '../lib/waf'
import type { WAFOverview, WAFSettings } from '../types'

function settings(overrides: Partial<WAFSettings> = {}): WAFSettings {
  return {
    enabled: true,
    mode: 'block',
    rules: {
      ip_blacklist: true,
      probe_path: true,
      path_traversal: true,
      scanner_ua: true,
      sql_injection: true,
      xss: true,
      command_injection: true,
      rate_limit: true,
      concurrency_limit: false,
    },
    ip_blacklist: [],
    ip_whitelist: [],
    exclude_paths: [],
    body_exclude_paths: [],
    inspect_body: true,
    body_limit_kb: 64,
    capture_body: {
      enabled: true,
      max_kb: 8_192,
      max_total_mb: 1_024,
      retention_days: 7,
    },
    rate_limit: { enabled: true, count: 600, window_seconds: 60 },
    concurrency_limit: { enabled: false, count: 16 },
    auto_ban: {
      enabled: false,
      threshold: 20,
      window_seconds: 600,
      duration_seconds: 3_600,
    },
    custom_rules: [],
    retention_days: 7,
    max_records: 50_000,
    ...overrides,
  }
}

describe('custom rule summary', () => {
  test('a condition is described with its field, operator and quoted value', () => {
    expect(
      describeCondition({
        field: 'path',
        operator: 'prefix',
        value: '/v1/chat/completions',
      })
    ).toBe('path prefix "/v1/chat/completions"')
  })

  test('a header condition names the header and long values are shortened', () => {
    expect(
      describeCondition({
        field: 'header',
        operator: 'contains',
        value: 'a'.repeat(120),
        header_name: 'x-api-key',
      })
    ).toBe(`header x-api-key contains "${'a'.repeat(39)}…"`)
  })

  test('a rule lists its methods and joins conditions with the match mode', () => {
    const rule = {
      methods: ['POST', 'GET'],
      match: 'all' as const,
      conditions: [
        { field: 'path' as const, operator: 'prefix' as const, value: '/v1' },
        { field: 'ua' as const, operator: 'contains' as const, value: 'curl' },
      ],
    }
    expect(describeCustomRule(rule, 'All methods')).toBe(
      'POST, GET · path prefix "/v1" AND ua contains "curl"'
    )
    expect(describeRuleConditions({ ...rule, match: 'any' })).toBe(
      'path prefix "/v1" OR ua contains "curl"'
    )
    expect(describeCustomRule({ ...rule, methods: [] }, 'All methods')).toBe(
      'All methods · path prefix "/v1" AND ua contains "curl"'
    )
  })
})

describe('record filter serialization', () => {
  test('empty and blank filters are dropped while paging is normalized', () => {
    expect(
      toWafRecordQuery(
        {
          rule: 'custom:cr_1',
          action: 'block',
          ip: ' 1.2.3.4 ',
          path: '   ',
          start: 1_764_000_000,
        },
        0,
        500
      )
    ).toEqual({
      page: 1,
      page_size: 100,
      rule: 'custom:cr_1',
      action: 'block',
      ip: '1.2.3.4',
      start: 1_764_000_000,
    })
  })

  test('an unknown action is treated as no filter', () => {
    expect(
      toWafRecordQuery({ rule: '', action: '', ip: '', path: '' }, 2, 20)
    ).toEqual({ page: 2, page_size: 20 })
  })
})

describe('settings normalization', () => {
  test('methods are trimmed, upper-cased and de-duplicated', () => {
    expect(parseWafMethods(' post, Get ,POST, , ')).toEqual(['POST', 'GET'])
    expect(parseWafMethods('')).toEqual([])
  })

  test('text areas keep blank lines while editing and drop them on save', () => {
    expect(splitWafLines('1.2.3.4\n\n10.0.0.0/8')).toEqual([
      '1.2.3.4',
      '',
      '10.0.0.0/8',
    ])
    expect(
      toWafPayload(settings({ ip_blacklist: [' 1.2.3.4 ', '', '10.0.0.0/8'] }))
        .ip_blacklist
    ).toEqual(['1.2.3.4', '10.0.0.0/8'])
  })

  test('out-of-range numbers are clamped and CC switches follow the rule switches', () => {
    const payload = toWafPayload(
      settings({
        body_limit_kb: 0,
        rate_limit: { enabled: false, count: 999_999, window_seconds: 5 },
        concurrency_limit: { enabled: true, count: 4 },
      })
    )
    expect(payload.body_limit_kb).toBe(1)
    expect(payload.rate_limit).toEqual({
      enabled: true,
      count: 100_000,
      window_seconds: 10,
    })
    expect(payload.concurrency_limit).toEqual({
      enabled: false,
      count: 4,
    })
    expect(isWafNumbersValid(settings({ retention_days: 0 }))).toBe(false)
    expect(isWafNumbersValid(settings())).toBe(true)
    expect(clampWafNumber('max_records', 0)).toBe(1_000)
  })

  test('auto ban numbers are clamped and validated before saving', () => {
    const payload = toWafPayload(
      settings({
        auto_ban: {
          enabled: true,
          threshold: 0,
          window_seconds: 5,
          duration_seconds: 999_999,
        },
      })
    )
    expect(payload.auto_ban).toEqual({
      enabled: true,
      threshold: 1,
      window_seconds: 10,
      duration_seconds: 604_800,
    })
    expect(isWafNumbersValid(settings())).toBe(true)
    expect(
      isWafNumbersValid(
        settings({
          auto_ban: {
            enabled: true,
            threshold: 20,
            window_seconds: 5,
            duration_seconds: 3_600,
          },
        })
      )
    ).toBe(false)
  })

  test('captured body limits are clamped and validated before saving', () => {
    const payload = toWafPayload(
      settings({
        capture_body: {
          enabled: true,
          max_kb: 0,
          max_total_mb: 0,
          retention_days: 500,
        },
      })
    )
    expect(payload.capture_body).toEqual({
      enabled: true,
      max_kb: 1,
      max_total_mb: 64,
      retention_days: 90,
    })
    expect(isWafNumbersValid(settings())).toBe(true)
    expect(
      isWafNumbersValid(
        settings({
          capture_body: {
            enabled: true,
            max_kb: 8_192,
            max_total_mb: 1_024,
            retention_days: 0,
          },
        })
      )
    ).toBe(false)
  })

  test('custom rules are normalized before saving', () => {
    const normalized = normalizeCustomRule({
      id: 'cr_1',
      name: '  Rule  ',
      enabled: true,
      action: 'block',
      match: 'any',
      methods: [' post ', 'POST', 'get'],
      conditions: [
        {
          field: 'header',
          operator: 'contains',
          value: ' secret ',
          header_name: ' x-api-key ',
        },
        {
          field: 'path',
          operator: 'prefix',
          value: '/v1',
          header_name: 'ignored',
        },
      ],
    })
    expect(normalized).toEqual({
      id: 'cr_1',
      name: 'Rule',
      enabled: true,
      action: 'block',
      match: 'any',
      methods: ['POST', 'GET'],
      conditions: [
        {
          field: 'header',
          operator: 'contains',
          value: 'secret',
          header_name: 'x-api-key',
        },
        { field: 'path', operator: 'prefix', value: '/v1' },
      ],
    })
  })

  test('enabled rule count covers the switches the admin turned on', () => {
    expect(
      countEnabledRules(
        settings({ rules: { ...settings().rules, rate_limit: false } }).rules
      )
    ).toBe(7)
  })
})

test('overview is reduced to the editable settings and back', () => {
  const overview: WAFOverview = {
    ...settings(),
    client_ip: '203.0.113.7',
    stats: {
      window_hours: 24,
      blocked: 0,
      monitored: 0,
      total: 0,
      by_rule: [],
    },
    storage: { records_total: 0, oldest_created_at: 0 },
  }
  const editable = toWafSettings(overview)
  expect(editable).not.toHaveProperty('client_ip')
  expect(editable).not.toHaveProperty('stats')
  expect(editable).not.toHaveProperty('storage')
  expect(editable.rate_limit).toEqual({
    enabled: true,
    count: 600,
    window_seconds: 60,
  })
  expect(editable.custom_rules).toEqual([])
})
