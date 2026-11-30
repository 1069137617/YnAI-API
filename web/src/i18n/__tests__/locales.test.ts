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

import en from '../locales/en.json'
import fr from '../locales/fr.json'
import ja from '../locales/ja.json'
import ru from '../locales/ru.json'
import vi from '../locales/vi.json'
import zhTW from '../locales/zh-TW.json'
import zhCN from '../locales/zh.json'

/**
 * i18n is initialized with `resources = { en, zhCN, ... }` and no explicit
 * namespace, so i18next resolves a key at `resources[lang].translation.<key>`.
 * A key that ends up at the JSON root (a sibling of `translation` instead of a
 * child) is unreachable and the UI silently renders the English key itself —
 * that is how the aggregate-key dialog shipped untranslated in v1.1.0-rc2-yn.
 */
const localeFiles: Record<string, Record<string, unknown>> = {
  en,
  zhCN,
  zhTW,
  fr,
  ru,
  ja,
  vi,
}

const flatten = (
  value: unknown,
  prefix = '',
  out: Record<string, string> = {}
): Record<string, string> => {
  if (value === null || typeof value !== 'object') {
    out[prefix] = String(value)
    return out
  }
  for (const [key, child] of Object.entries(value as Record<string, unknown>)) {
    flatten(child, prefix ? `${prefix}.${key}` : key, out)
  }
  return out
}

describe('i18n locale files', () => {
  test.each(Object.keys(localeFiles))(
    '%s exposes only the translation namespace at the file root',
    (name) => {
      expect(Object.keys(localeFiles[name])).toEqual(['translation'])
    }
  )

  test('every locale defines the same key set as the English base', () => {
    const reference = new Set(Object.keys(flatten(localeFiles.en.translation)))
    for (const [name, file] of Object.entries(localeFiles)) {
      if (name === 'en') continue
      const keys = new Set(Object.keys(flatten(file.translation)))
      expect({
        locale: name,
        missing: [...reference].filter((key) => !keys.has(key)),
        extra: [...keys].filter((key) => !reference.has(key)),
      }).toEqual({ locale: name, missing: [], extra: [] })
    }
  })

  test('no locale ships an empty translation value', () => {
    for (const [name, file] of Object.entries(localeFiles)) {
      const empty = Object.entries(flatten(file.translation))
        .filter(([, value]) => value.trim() === '')
        .map(([key]) => key)
      expect({ locale: name, empty }).toEqual({ locale: name, empty: [] })
    }
  })
})
