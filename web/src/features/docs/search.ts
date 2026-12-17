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
import { DOC_PAGES, markdownToPlainText } from './content'
import type { DocSection, DocSearchHit } from './types'

/** 围绕第一个命中词截取一段搜索摘要。 */
function makeExcerpt(text: string, terms: string[]): string {
  const lower = text.toLowerCase()
  let position = -1
  for (const term of terms) {
    const index = lower.indexOf(term)
    if (index >= 0 && (position < 0 || index < position)) {
      position = index
    }
  }
  if (position < 0) {
    return text.length > 112 ? `${text.slice(0, 112).trim()}…` : text
  }
  const start = Math.max(0, position - 32)
  const end = Math.min(text.length, start + 112)
  const excerpt = text.slice(start, end).trim()
  return `${start > 0 ? '…' : ''}${excerpt}${end < text.length ? '…' : ''}`
}

/**
 * 站内搜索：按空格拆分关键词，标题命中优先于正文命中。
 * 每个页面只返回最相关的一个小节；标题/描述命中优先给出页面级结果。
 */
export function searchDocs(rawQuery: string, limit = 8): DocSearchHit[] {
  const query = rawQuery.trim().toLowerCase()
  if (!query) return []
  const terms = query.split(/\s+/).filter(Boolean)
  if (terms.length === 0) return []

  const hits: Array<{ hit: DocSearchHit; order: number }> = []

  DOC_PAGES.forEach((page, order) => {
    const header = `${page.title} ${page.description}`.toLowerCase()
    const headerMatches = terms.every((term) => header.includes(term))
    let best: { section: DocSection; score: number; text: string } | null = null

    for (const section of page.sections) {
      const sectionTitle = section.title.toLowerCase()
      const bodyText = markdownToPlainText(section.body)
      const haystack = `${sectionTitle} ${bodyText}`.toLowerCase()
      if (!terms.every((term) => haystack.includes(term))) continue

      let score = 30
      if (headerMatches) score += 50
      if (sectionTitle.includes(query)) score += 40
      else if (terms.every((term) => sectionTitle.includes(term))) score += 20
      if (haystack.includes(query)) score += 10

      if (!best || score > best.score) {
        best = { section, score, text: bodyText }
      }
    }

    if (best) {
      hits.push({
        hit: {
          page,
          section: best.section,
          excerpt: makeExcerpt(best.text, terms),
          score: best.score,
        },
        order,
      })
      return
    }

    if (headerMatches) {
      hits.push({
        hit: {
          page,
          section: null,
          excerpt: page.description,
          score: 20,
        },
        order,
      })
    }
  })

  hits.sort((a, b) => b.hit.score - a.hit.score || a.order - b.order)
  return hits.slice(0, limit).map((item) => item.hit)
}
