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
/** 文档分类：使用文档与接口文档分开，计费与排查各自成组。 */
export type DocCategoryId = 'usage' | 'api' | 'billing' | 'help'

export interface DocCategory {
  id: DocCategoryId
  title: string
  description: string
}

/** 由 Markdown 的二级标题拆分出的正文小节。 */
export interface DocSection {
  id: string
  title: string
  body: string
}

export interface DocPage {
  slug: string
  category: DocCategoryId | null
  title: string
  description: string
  markdown: string
  sections: DocSection[]
  plainText: string
}

export interface DocSearchHit {
  page: DocPage
  section: DocSection | null
  excerpt: string
  score: number
}
