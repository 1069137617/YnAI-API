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
import { toIntlLocale } from '@/i18n/languages'

// 公开页面的标签页标题：键是路径，值是已有的 i18n 文案键。
const PAGE_TITLE_KEYS: Record<string, string> = {
  '/pricing': 'Model Square',
  '/rankings': 'Rankings',
  '/about': 'About',
  '/docs': 'Docs',
  '/user-agreement': 'User Agreement',
  '/privacy-policy': 'Privacy Policy',
}

export interface DocumentSeoInput {
  pathname: string
  systemName: string
  translate: (key: string) => string
  language?: string | null
}

// normalizePath 去掉末尾斜杠，让 /pricing 与 /pricing/ 落到同一条规则上。
export function normalizeSeoPath(pathname: string): string {
  const trimmed = pathname.trim()
  if (!trimmed) return '/'
  const withoutTrailing = trimmed.replace(/\/+$/, '')
  return withoutTrailing || '/'
}

// modelNameFromPath 从 /pricing/<model> 里取出模型名，其它路径返回 undefined。
export function modelNameFromPath(pathname: string): string | undefined {
  const path = normalizeSeoPath(pathname)
  if (!path.startsWith('/pricing/')) return undefined
  const raw = path.slice('/pricing/'.length)
  if (!raw) return undefined
  try {
    return decodeURIComponent(raw)
  } catch {
    return raw
  }
}

function joinTitle(parts: (string | undefined)[]): string {
  return parts
    .filter((part): part is string => Boolean(part && part.trim()))
    .map((part) => part.trim())
    .join(' · ')
}

// documentTitleFor 给出浏览器标签页标题。服务端已经把 TDK 写进首屏 HTML，
// 这里负责客户端路由切换后的同步，避免整站标签页一直停在首页标题。
export function documentTitleFor(input: {
  pathname: string
  systemName: string
  translate: (key: string) => string
}): string {
  const path = normalizeSeoPath(input.pathname)
  const pageKey = PAGE_TITLE_KEYS[path]
  if (pageKey) {
    return joinTitle([input.translate(pageKey), input.systemName])
  }
  // 文档子页共享“文档”前缀，具体页面标题由文档站内部展示。
  if (path.startsWith('/docs/')) {
    return joinTitle([input.translate('Docs'), input.systemName])
  }
  const model = modelNameFromPath(path)
  if (model) {
    return joinTitle([
      model,
      input.translate(PAGE_TITLE_KEYS['/pricing']),
      input.systemName,
    ])
  }
  return joinTitle([input.systemName])
}

// documentLangFor 把界面语言码转成合法的 BCP-47 标签供 <html lang> 使用。
export function documentLangFor(language?: string | null): string {
  return toIntlLocale(language) ?? 'en'
}

// applyDocumentSeo 同步标签页标题与 <html lang>。服务端默认按中文输出，
// 用户切换语言或跳转路由后在这里纠正。
export function applyDocumentSeo(input: DocumentSeoInput): void {
  if (typeof document === 'undefined') return
  document.title = documentTitleFor(input)
  document.documentElement.lang = documentLangFor(input.language)
}
