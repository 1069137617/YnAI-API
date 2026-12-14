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
import { safeJsonParse } from '../utils/json-parser'

/** 一次分组改名：把旧分组名换成分组设置里新填的名字。 */
export type GroupRename = {
  from: string
  to: string
}

/** 保存前后的「分组名来源」：三个以分组名为键的配置项。 */
export type GroupNameSources = {
  GroupRatio: string
  UserUsableGroups: string
  TopupGroupRatio: string
}

/** 需要跟着分组名一起改写的引用型配置项。 */
export type GroupReferenceSources = {
  AutoGroups: string
  GroupGroupRatio: string
  GroupSpecialUsableGroup: string
}

export type GroupRenameAnalysis = {
  /** 检测到的一对一改名；不是改名时为 null。 */
  rename: GroupRename | null
  /** 同时删除了分组又新增了分组，无法判断对应关系。 */
  ambiguous: boolean
}

function parseObjectKeys(raw: string): string[] {
  const parsed = safeJsonParse<Record<string, unknown>>(raw, {
    fallback: {},
    silent: true,
  })
  return Object.keys(parsed)
}

function parseStringArray(raw: string): string[] {
  const parsed = safeJsonParse<unknown>(raw, { fallback: [], silent: true })
  if (!Array.isArray(parsed)) return []
  return parsed.filter((item): item is string => typeof item === 'string')
}

function collectGroupNames(sources: GroupNameSources): string[] {
  const names = new Set([
    ...parseObjectKeys(sources.GroupRatio),
    ...parseObjectKeys(sources.UserUsableGroups),
    ...parseObjectKeys(sources.TopupGroupRatio),
  ])
  return [...names]
}

/**
 * 对比保存前后的分组名，判断这次保存是不是一次「分组改名」。
 * 一对一改名可以安全迁移数据；同时删旧组又加新组时无法确定对应关系，
 * 交给界面提示管理员分开操作，避免把数据搬到错误的分组上。
 */
export function analyzeGroupRename(
  baseline: GroupNameSources,
  current: GroupNameSources
): GroupRenameAnalysis {
  const before = collectGroupNames(baseline)
  const after = collectGroupNames(current)
  const removed = before.filter((name) => !after.includes(name))
  const added = after.filter((name) => !before.includes(name))

  if (removed.length === 0 || added.length === 0) {
    return { rename: null, ambiguous: false }
  }
  if (removed.length === 1 && added.length === 1) {
    return { rename: { from: removed[0], to: added[0] }, ambiguous: false }
  }
  return { rename: null, ambiguous: true }
}

/**
 * 把引用型配置里的旧分组名换成新名字：
 * 自动分组列表、跨分组倍率（外层与内层键）、特殊可用分组（含 "-:" / "+:" 前缀）。
 * 解析失败的配置原样返回，等后端校验时再报错。
 */
export function renameGroupReferences(
  sources: GroupReferenceSources,
  rename: GroupRename
): GroupReferenceSources {
  return {
    AutoGroups: renameAutoGroups(sources.AutoGroups, rename),
    GroupGroupRatio: renameNestedMapKeys(sources.GroupGroupRatio, rename),
    GroupSpecialUsableGroup: renameSpecialUsableGroup(
      sources.GroupSpecialUsableGroup,
      rename
    ),
  }
}

function renameAutoGroups(raw: string, rename: GroupRename): string {
  const groups = parseStringArray(raw)
  if (!groups.includes(rename.from)) return raw
  const renamed: string[] = []
  for (const group of groups) {
    const next = group === rename.from ? rename.to : group
    if (renamed.includes(next)) continue
    renamed.push(next)
  }
  return JSON.stringify(renamed, null, 2)
}

function renameNestedMapKeys(raw: string, rename: GroupRename): string {
  const parsed = safeJsonParse<Record<string, Record<string, unknown>> | null>(
    raw,
    {
      fallback: null,
      silent: true,
    }
  )
  if (!parsed) return raw

  let changed = false
  const renamed: Record<string, Record<string, unknown>> = {}
  for (const [outer, inner] of Object.entries(parsed)) {
    const renamedInner: Record<string, unknown> = {}
    for (const [key, value] of Object.entries(inner ?? {})) {
      if (key === rename.from) {
        renamedInner[rename.to] = value
        changed = true
        continue
      }
      renamedInner[key] = value
    }
    if (outer === rename.from) {
      renamed[rename.to] = renamedInner
      changed = true
      continue
    }
    renamed[outer] = renamedInner
  }
  return changed ? JSON.stringify(renamed, null, 2) : raw
}

function renameSpecialUsableGroup(raw: string, rename: GroupRename): string {
  const parsed = safeJsonParse<Record<string, Record<string, string>> | null>(
    raw,
    {
      fallback: null,
      silent: true,
    }
  )
  if (!parsed) return raw

  let changed = false
  const renamed: Record<string, Record<string, string>> = {}
  for (const [outer, inner] of Object.entries(parsed)) {
    const renamedInner: Record<string, string> = {}
    for (const [key, value] of Object.entries(inner ?? {})) {
      const renamedKey = renameSpecialKey(key, rename)
      if (renamedKey !== key) changed = true
      renamedInner[renamedKey] = value
    }
    if (outer === rename.from) {
      renamed[rename.to] = renamedInner
      changed = true
      continue
    }
    renamed[outer] = renamedInner
  }
  return changed ? JSON.stringify(renamed, null, 2) : raw
}

function renameSpecialKey(key: string, rename: GroupRename): string {
  for (const prefix of ['-:', '+:']) {
    if (key.startsWith(prefix)) {
      return key.slice(prefix.length) === rename.from ? prefix + rename.to : key
    }
  }
  return key === rename.from ? rename.to : key
}
