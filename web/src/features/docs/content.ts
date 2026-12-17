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
import aggregateKeysMd from './content/aggregate-keys.md?raw'
import authenticationMd from './content/authentication.md?raw'
import claudeMd from './content/claude.md?raw'
import consoleGuideMd from './content/console-guide.md?raw'
import errorsMd from './content/errors.md?raw'
import faqMd from './content/faq.md?raw'
import geminiMd from './content/gemini.md?raw'
import modelsPricingMd from './content/models-pricing.md?raw'
import openaiMd from './content/openai.md?raw'
import overviewMd from './content/overview.md?raw'
import quickstartMd from './content/quickstart.md?raw'
import usageLogsMd from './content/usage-logs.md?raw'
import type { DocCategory, DocPage, DocSection } from './types'

export const DOC_CATEGORIES: DocCategory[] = [
  {
    id: 'usage',
    title: '使用文档',
    description: '从创建密钥到控制台日常使用，覆盖聚合密钥与常见操作。',
  },
  {
    id: 'api',
    title: '接口文档',
    description: '基础地址、鉴权方式，以及 OpenAI、Claude、Gemini 兼容接口。',
  },
  {
    id: 'billing',
    title: '计费与用量',
    description: '分组与模型定价、额度，以及使用日志中 Token 与费用的口径。',
  },
  {
    id: 'help',
    title: '帮助与排查',
    description: '常见 HTTP 状态码、排查步骤与高频问题解答。',
  },
]

/**
 * 把文档正文按二级标题拆成小节，代码块里的 ## 不当作标题。
 * 每个小节生成稳定的 section-N 锚点，供页内目录与搜索结果定位。
 */
export function parseDocSections(markdown: string): DocSection[] {
  const lines = markdown.replaceAll('\r\n', '\n').split('\n')
  const sections: DocSection[] = []
  let title = ''
  let buffer: string[] = []
  let inFence = false

  const flush = () => {
    if (!title) return
    const body = buffer.join('\n').trim()
    sections.push({
      id: `section-${sections.length + 1}`,
      title: title.replaceAll('**', '').trim(),
      body,
    })
  }

  for (const line of lines) {
    if (/^\s*```/.test(line)) {
      inFence = !inFence
    }
    if (!inFence) {
      const heading = /^##\s+(.+?)\s*$/.exec(line)
      if (heading) {
        flush()
        title = heading[1]
        buffer = []
        continue
      }
    }
    if (title) buffer.push(line)
  }
  flush()
  return sections
}

/**
 * 去掉 Markdown 标记，得到用于站内搜索与摘要的纯文本。
 * 只做轻量清理，不试图解析全部 Markdown 语法。
 */
export function markdownToPlainText(markdown: string): string {
  return markdown
    .replaceAll('\r\n', '\n')
    .replaceAll(/^\s*\|?\s*:?-{3,}.*$/gm, ' ')
    .replaceAll(/```[a-zA-Z0-9_-]*\n?/g, ' ')
    .replaceAll(/`([^`]+)`/g, '$1')
    .replaceAll(/!\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replaceAll(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replaceAll(/^#{1,6}\s+/gm, '')
    .replaceAll(/^\s*>\s?/gm, '')
    .replaceAll(/^\s*[-*+]\s+/gm, '')
    .replaceAll(/^\s*\d+\.\s+/gm, '')
    .replaceAll(/\*\*|__|~~/g, '')
    .replaceAll('|', ' ')
    .replaceAll(/\s+/g, ' ')
    .trim()
}

const sourcePages: Array<
  Pick<DocPage, 'slug' | 'category' | 'title' | 'description' | 'markdown'>
> = [
  {
    slug: 'overview',
    category: null,
    title: '文档首页',
    description: 'YnAI 网关的使用文档与接口文档入口。',
    markdown: overviewMd,
  },
  {
    slug: 'quickstart',
    category: 'usage',
    title: '快速开始',
    description: '创建 API 密钥、选择模型并完成第一次接口调用。',
    markdown: quickstartMd,
  },
  {
    slug: 'console-guide',
    category: 'usage',
    title: '控制台指南',
    description: '数据看板、API 密钥、模型广场、钱包、订阅与游乐场。',
    markdown: consoleGuideMd,
  },
  {
    slug: 'aggregate-keys',
    category: 'usage',
    title: '聚合密钥',
    description: '一把密钥绑定多个分组时的模型选择、重试边界与计费。',
    markdown: aggregateKeysMd,
  },
  {
    slug: 'authentication',
    category: 'api',
    title: '基础地址与鉴权',
    description: 'Base URL、各协议鉴权头与 API 密钥管理建议。',
    markdown: authenticationMd,
  },
  {
    slug: 'openai',
    category: 'api',
    title: 'OpenAI 兼容接口',
    description: '常用接口路径、cURL 与 openai SDK 接入示例。',
    markdown: openaiMd,
  },
  {
    slug: 'claude',
    category: 'api',
    title: 'Claude 兼容接口',
    description: 'Messages 接口、anthropic SDK 与 input_tokens 口径说明。',
    markdown: claudeMd,
  },
  {
    slug: 'gemini',
    category: 'api',
    title: 'Gemini 原生接口',
    description: 'generateContent 路径、x-goog-api-key 鉴权与请求示例。',
    markdown: geminiMd,
  },
  {
    slug: 'models-pricing',
    category: 'billing',
    title: '模型与计费',
    description: '模型广场、分组倍率、按量/按次/动态计费与额度说明。',
    markdown: modelsPricingMd,
  },
  {
    slug: 'usage-logs',
    category: 'billing',
    title: '用量与日志',
    description: 'Token 归一化、缓存命中、Thinking Tokens 与费用说明。',
    markdown: usageLogsMd,
  },
  {
    slug: 'errors',
    category: 'help',
    title: '错误码与排查',
    description: '常见 HTTP 状态码、排查顺序与反馈问题时需要的信息。',
    markdown: errorsMd,
  },
  {
    slug: 'faq',
    category: 'help',
    title: '常见问题',
    description: '密钥、模型权限、429、输入 Token 与聚合密钥问答。',
    markdown: faqMd,
  },
]

export const DOC_PAGES: DocPage[] = sourcePages.map((page) => {
  const sections = parseDocSections(page.markdown)
  return {
    ...page,
    sections,
    plainText: sections
      .map((section) => `${section.title} ${markdownToPlainText(section.body)}`)
      .join(' '),
  }
})

export const DOCS_OVERVIEW = DOC_PAGES[0]

/** 不传 slug 表示文档首页；未知 slug 返回 undefined 供页面渲染未找到状态。 */
export function getDocPage(slug?: string): DocPage | undefined {
  if (!slug) return DOCS_OVERVIEW
  return DOC_PAGES.find((page) => page.slug === slug)
}

export function getDocPager(slug: string): {
  previous?: DocPage
  next?: DocPage
} {
  // 文档首页不参与上一篇/下一篇，避免分类卡片之后又出现文档首页的导航项。
  const pages = DOC_PAGES.filter((page) => page.slug !== 'overview')
  if (slug === 'overview') return { next: pages[0] }
  const index = pages.findIndex((page) => page.slug === slug)
  if (index < 0) return {}
  return {
    previous: index > 0 ? pages[index - 1] : undefined,
    next: index < pages.length - 1 ? pages[index + 1] : undefined,
  }
}

export function getDocsByCategory(categoryId: DocCategory['id']): DocPage[] {
  return DOC_PAGES.filter((page) => page.category === categoryId)
}
