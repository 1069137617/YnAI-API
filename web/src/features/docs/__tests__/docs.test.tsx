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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { DOC_CATEGORIES, DOC_PAGES, parseDocSections } from '../content'
import { DocsSite } from '../index'
import { searchDocs } from '../search'

vi.mock('@/hooks/use-notifications', () => ({
  useNotifications: () => ({
    popoverOpen: false,
    setPopoverOpen: () => undefined,
    unreadCount: 0,
    activeTab: 'notice',
    setActiveTab: () => undefined,
    notice: null,
    announcements: [],
    loading: false,
  }),
}))

async function renderDocs(
  initialPath: string,
  headerModules?: Record<string, unknown>
) {
  window.history.replaceState(null, '', '/docs')
  const rootRoute = createRootRoute()
  const docsIndexRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/docs',
    component: () => <DocsSite />,
  })
  const docsSlugRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/docs/$slug',
    component: function DocsSlugRoute() {
      const { slug } = docsSlugRoute.useParams()
      return <DocsSite slug={slug} />
    },
  })
  const router = createRouter({
    routeTree: rootRoute.addChildren([docsIndexRoute, docsSlugRoute]),
    history: createMemoryHistory({ initialEntries: [initialPath] }),
  })
  await router.load()
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  queryClient.setQueryData(STATUS_QUERY_KEY, {
    HeaderNavModules: JSON.stringify(
      headerModules ?? {
        home: true,
        console: true,
        pricing: { enabled: true, requireAuth: false },
        rankings: { enabled: true, requireAuth: false },
        docs: true,
        search: true,
        about: false,
      }
    ),
    system_name: 'YnAI API',
    logo: '',
    user_agreement_enabled: false,
    privacy_policy_enabled: false,
  })
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  return router
}

describe('docs content', () => {
  it('按二级标题拆分小节，并忽略代码块里的 ## 行', () => {
    const sections = parseDocSections(
      [
        '## 第一节',
        '正文一',
        '```bash',
        '## 这不是标题',
        '```',
        '## 第二节',
        '正文二',
      ].join('\n')
    )
    expect(sections.map((section) => section.title)).toEqual([
      '第一节',
      '第二节',
    ])
    expect(sections.map((section) => section.id)).toEqual([
      'section-1',
      'section-2',
    ])
    expect(sections[0].body).toContain('## 这不是标题')
  })

  it('每个文档页都归属分类、带有正文小节且 slug 唯一', () => {
    const slugs = DOC_PAGES.map((page) => page.slug)
    expect(new Set(slugs).size).toBe(slugs.length)
    expect(DOC_PAGES.length).toBeGreaterThanOrEqual(10)
    const categoryIds = new Set(DOC_CATEGORIES.map((item) => item.id))
    for (const page of DOC_PAGES.slice(1)) {
      expect(page.category).not.toBeNull()
      expect(page.category !== null && categoryIds.has(page.category)).toBe(
        true
      )
      expect(page.sections.length).toBeGreaterThan(0)
      expect(page.plainText.length).toBeGreaterThan(20)
    }
  })

  it('站内检索优先命中标题与关键内容', () => {
    expect(searchDocs('聚合密钥')[0]?.page.slug).toBe('aggregate-keys')
    expect(searchDocs('x-goog-api-key')[0]?.page.slug).toBe('gemini')
    expect(searchDocs('不存在的关键词组合')).toEqual([])
    expect(searchDocs('   ')).toEqual([])
  })
})

describe('DocsSite', () => {
  it('渲染文档页、侧栏导航、页内目录与上一篇入口', async () => {
    await renderDocs('/docs/usage-logs')

    expect(
      screen.getByRole('heading', { level: 1, name: '用量与日志' })
    ).toBeInTheDocument()
    expect(document.querySelector('.ynl-threads')).toBeNull()
    const sidebar = document.querySelector('.ynd-sidebar') as HTMLElement
    const nav = within(sidebar).getByRole('navigation', {
      name: 'Documentation navigation',
    })
    expect(within(nav).getByRole('link', { name: '聚合密钥' })).toHaveAttribute(
      'href',
      '/docs/aggregate-keys'
    )
    const active = within(nav).getByRole('link', { name: '用量与日志' })
    expect(active).toHaveAttribute('aria-current', 'page')
    const toc = screen.getByRole('complementary', { name: 'On this page' })
    expect(
      within(toc).getByRole('link', {
        name: '输入 Token 与缓存：Claude 的特别口径',
      })
    ).toHaveAttribute('href', '#section-2')
    expect(document.querySelector('#section-2')).not.toBeNull()
    const pager = document.querySelector('.ynd-pager') as HTMLElement
    expect(
      within(pager).getByRole('link', { name: /模型与计费/ })
    ).toHaveAttribute('href', '/docs/models-pricing')
    expect(
      within(pager).getByRole('link', { name: /错误码与排查/ })
    ).toHaveAttribute('href', '/docs/errors')
  })

  it('文档首页展示接口与使用分类卡片，并链接到各篇文档', async () => {
    await renderDocs('/docs')

    expect(
      screen.getByRole('heading', { level: 1, name: '文档首页' })
    ).toBeInTheDocument()
    expect(
      screen.getByRole('heading', { level: 2, name: '接口文档' })
    ).toBeInTheDocument()
    const quickstartLinks = screen.getAllByRole('link', { name: /快速开始/ })
    expect(
      quickstartLinks.some(
        (link) => link.getAttribute('href') === '/docs/quickstart'
      )
    ).toBe(true)
  })

  it('搜索框列出跨页结果，点击结果可跳到对应文档页', async () => {
    const user = userEvent.setup()
    await renderDocs('/docs')

    const form = screen.getByRole('search')
    await user.type(
      within(form).getByRole('searchbox', { name: 'Search documentation' }),
      'Claude'
    )
    const result = await within(form).findByRole('link', {
      name: /Claude 兼容接口/,
    })
    expect(result.getAttribute('href')).toContain('/docs/claude')

    await user.click(result)
    expect(
      await screen.findByRole('heading', { level: 1, name: 'Claude 兼容接口' })
    ).toBeInTheDocument()
  })

  it('没有匹配结果时显示空状态', async () => {
    const user = userEvent.setup()
    await renderDocs('/docs')

    await user.type(screen.getByRole('searchbox'), 'zzzz-no-such-doc')
    expect(
      await within(screen.getByRole('search')).findByText(
        'No matching documents'
      )
    ).toBeInTheDocument()
  })

  it('顶部导航配置关闭搜索时不渲染搜索框', async () => {
    await renderDocs('/docs', { search: false })

    expect(
      screen.getByRole('heading', { level: 1, name: 'Documentation Center' })
    ).toBeInTheDocument()
    expect(screen.queryByRole('search')).toBeNull()
    expect(screen.queryByRole('searchbox')).toBeNull()
  })

  it('点击页内目录标题时平滑定位并高亮对应小节', async () => {
    const user = userEvent.setup()
    await renderDocs('/docs/usage-logs')
    const toc = screen.getByRole('complementary', { name: 'On this page' })
    const link = within(toc).getByRole('link', {
      name: '输入 Token 与缓存：Claude 的特别口径',
    })
    const target = document.querySelector('#section-2') as HTMLElement
    const scrollSpy = vi.spyOn(target, 'scrollIntoView')

    await user.click(link)

    expect(scrollSpy).toHaveBeenCalledWith({
      behavior: 'smooth',
      block: 'start',
    })
    expect(link).toHaveClass('is-active')
    expect(link).toHaveAttribute('aria-current', 'location')
    expect(window.location.hash).toBe('#section-2')
    scrollSpy.mockRestore()
  })

  it('未知 slug 显示未找到状态并可直接返回文档首页', async () => {
    await renderDocs('/docs/not-a-page')

    expect(
      screen.getByRole('heading', { level: 1, name: 'Document not found' })
    ).toBeInTheDocument()
    expect(
      screen.getByRole('link', { name: 'Back to documentation home' })
    ).toHaveAttribute('href', '/docs')
    expect(
      screen.queryByRole('complementary', { name: 'On this page' })
    ).toBeNull()
  })
})
