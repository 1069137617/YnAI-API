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
  analyzeGroupRename,
  renameGroupReferences,
  type GroupNameSources,
} from '../group-rename'

function sources(
  groupRatio: Record<string, number>,
  userUsableGroups: Record<string, string> = {},
  topupGroupRatio: Record<string, number> = {}
): GroupNameSources {
  return {
    GroupRatio: JSON.stringify(groupRatio),
    UserUsableGroups: JSON.stringify(userUsableGroups),
    TopupGroupRatio: JSON.stringify(topupGroupRatio),
  }
}

describe('analyzeGroupRename', () => {
  test('detects a rename when one group name is replaced', () => {
    const analysis = analyzeGroupRename(
      sources({ default: 1, legacy: 0.8 }, { legacy: 'Legacy group' }),
      sources(
        { default: 1, 'legacy-plus': 0.8 },
        { 'legacy-plus': 'Legacy group' }
      )
    )
    expect(analysis).toEqual({
      rename: { from: 'legacy', to: 'legacy-plus' },
      ambiguous: false,
    })
  })

  test('does not treat adding or deleting a group as a rename', () => {
    const baseline = sources({ default: 1 })
    expect(
      analyzeGroupRename(baseline, sources({ default: 1, fresh: 1 }))
    ).toEqual({ rename: null, ambiguous: false })
    expect(analyzeGroupRename(baseline, sources({}))).toEqual({
      rename: null,
      ambiguous: false,
    })
  })

  test('flags a save that both deletes and adds several groups', () => {
    const analysis = analyzeGroupRename(
      sources({ default: 1, first: 1, second: 1 }),
      sources({ default: 1, third: 1 })
    )
    expect(analysis.rename).toBeNull()
    expect(analysis.ambiguous).toBe(true)
  })

  test('ignores unparsable group settings', () => {
    const analysis = analyzeGroupRename(
      { GroupRatio: 'not json', UserUsableGroups: '', TopupGroupRatio: '' },
      sources({ default: 1 })
    )
    expect(analysis).toEqual({ rename: null, ambiguous: false })
  })
})

describe('renameGroupReferences', () => {
  test('rewrites auto groups and drops the duplicate left by the rename', () => {
    const result = renameGroupReferences(
      {
        AutoGroups: JSON.stringify(['legacy', 'default', 'legacy-plus']),
        GroupGroupRatio: '{}',
        GroupSpecialUsableGroup: '{}',
      },
      { from: 'legacy', to: 'legacy-plus' }
    )
    expect(JSON.parse(result.AutoGroups)).toEqual(['legacy-plus', 'default'])
  })

  test('rewrites both outer and inner keys of inter-group overrides', () => {
    const result = renameGroupReferences(
      {
        AutoGroups: '[]',
        GroupGroupRatio: JSON.stringify({
          legacy: { default: 0.9 },
          vip: { legacy: 0.8, default: 1 },
        }),
        GroupSpecialUsableGroup: '{}',
      },
      { from: 'legacy', to: 'legacy-plus' }
    )
    expect(JSON.parse(result.GroupGroupRatio)).toEqual({
      'legacy-plus': { default: 0.9 },
      vip: { 'legacy-plus': 0.8, default: 1 },
    })
  })

  test('rewrites special usable group keys that carry a prefix', () => {
    const result = renameGroupReferences(
      {
        AutoGroups: '[]',
        GroupGroupRatio: '{}',
        GroupSpecialUsableGroup: JSON.stringify({
          legacy: { default: 'Default' },
          vip: {
            '+:legacy': 'Bonus',
            '-:legacy': 'Hidden',
            default: 'Default',
          },
        }),
      },
      { from: 'legacy', to: 'legacy-plus' }
    )
    expect(JSON.parse(result.GroupSpecialUsableGroup)).toEqual({
      'legacy-plus': { default: 'Default' },
      vip: {
        '+:legacy-plus': 'Bonus',
        '-:legacy-plus': 'Hidden',
        default: 'Default',
      },
    })
  })

  test('leaves settings untouched when the old name is not referenced', () => {
    const sources = {
      AutoGroups: '["default"]',
      GroupGroupRatio: '{"vip":{"default":0.9}}',
      GroupSpecialUsableGroup: '{"vip":{"+:default":"Default"}}',
    }
    expect(
      renameGroupReferences(sources, { from: 'legacy', to: 'legacy-plus' })
    ).toEqual(sources)
  })
})
