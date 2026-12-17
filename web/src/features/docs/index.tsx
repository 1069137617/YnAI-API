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
import { Link, useNavigate, useRouterState } from '@tanstack/react-router'
import { ArrowLeft, ArrowRight, Search } from 'lucide-react'
import {
  type FormEvent,
  type MouseEvent as ReactMouseEvent,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import { useTranslation } from 'react-i18next'

import { PublicLayout } from '@/components/layout'
import { Footer } from '@/components/layout/components/footer'
import { Markdown } from '@/components/ui/markdown'
import { useStatus } from '@/hooks/use-status'
import { parseHeaderNavModulesFromStatus } from '@/lib/nav-modules'
import { cn } from '@/lib/utils'

import {
  DOC_CATEGORIES,
  DOCS_OVERVIEW,
  getDocPage,
  getDocPager,
  getDocsByCategory,
} from './content'
import { searchDocs } from './search'
import type { DocPage } from './types'

import './docs.css'

interface DocsSiteProps {
  /** 不传表示 /docs 文档首页；未知 slug 显示“文档未找到”。 */
  slug?: string
}

interface DocsNavigationProps {
  activeSlug: string | null
  onNavigate?: () => void
}

function currentSiteOrigin(): string {
  if (typeof window === 'undefined') return ''
  return window.location.origin.replace(/\/+$/, '')
}

/** 把文档里的 {{origin}} 占位替换为当前站点地址，示例复制后即可直接运行。 */
function applyDocTokens(markdown: string, origin: string): string {
  return markdown.replaceAll('{{origin}}', origin)
}

/** 侧栏导航：四个分类，使用文档首页固定走 /docs，其余页面走 /docs/$slug。 */
function DocsNavigation(props: DocsNavigationProps) {
  const { t } = useTranslation()
  const linkClassName = (active: boolean) =>
    cn('ynd-nav__link', active && 'is-active')

  return (
    <nav className='ynd-nav' aria-label={t('Documentation navigation')}>
      {DOC_CATEGORIES.map((category) => {
        const pages = getDocsByCategory(category.id)
        return (
          <div key={category.id} className='ynd-nav__group'>
            <p className='ynd-nav__label'>{category.title}</p>
            <ul className='ynd-nav__list'>
              {category.id === 'usage' ? (
                <li>
                  <Link
                    to='/docs'
                    className={linkClassName(props.activeSlug === 'overview')}
                    aria-current={
                      props.activeSlug === 'overview' ? 'page' : undefined
                    }
                    onClick={props.onNavigate}
                  >
                    {DOCS_OVERVIEW.title}
                  </Link>
                </li>
              ) : null}
              {pages.map((page) => {
                const active = props.activeSlug === page.slug
                return (
                  <li key={page.slug}>
                    <Link
                      to='/docs/$slug'
                      params={{ slug: page.slug }}
                      className={linkClassName(active)}
                      aria-current={active ? 'page' : undefined}
                      onClick={props.onNavigate}
                    >
                      {page.title}
                    </Link>
                  </li>
                )
              })}
            </ul>
          </div>
        )
      })}
    </nav>
  )
}

/** 文档首页的分类卡片：与首页特性卡同一套发丝描边、圆角与轻悬停。 */
function DocCategoryCards() {
  return (
    <section className='ynd-categories'>
      <div className='ynd-cat-grid'>
        {DOC_CATEGORIES.map((category, index) => {
          const pages = getDocsByCategory(category.id)
          return (
            <article key={category.id} className='ynd-cat-card'>
              <div className='ynd-cat-card__top'>
                <span className='ynd-cat-card__index'>
                  {String(index + 1).padStart(2, '0')}
                </span>
                <h2 className='ynd-cat-card__title'>{category.title}</h2>
              </div>
              <p className='ynd-cat-card__desc'>{category.description}</p>
              <ul className='ynd-cat-card__links'>
                {pages.map((page) => (
                  <li key={page.slug}>
                    <Link
                      to='/docs/$slug'
                      params={{ slug: page.slug }}
                      className='ynd-cat-card__link'
                    >
                      <span>{page.title}</span>
                      <ArrowRight
                        className='size-3.5 shrink-0'
                        strokeWidth={1.6}
                        aria-hidden='true'
                      />
                    </Link>
                  </li>
                ))}
              </ul>
            </article>
          )
        })}
      </div>
    </section>
  )
}

function DocsPager(props: { page: DocPage }) {
  const { t } = useTranslation()
  const { previous, next } = getDocPager(props.page.slug)
  if (!previous && !next) return null

  return (
    <nav className='ynd-pager' aria-label={t('Documentation pagination')}>
      {previous ? (
        <Link
          to='/docs/$slug'
          params={{ slug: previous.slug }}
          className='ynd-pager__link'
        >
          <span className='ynd-pager__label'>
            <ArrowLeft
              className='size-3.5'
              strokeWidth={1.6}
              aria-hidden='true'
            />
            {t('Previous')}
          </span>
          <span className='ynd-pager__title'>{previous.title}</span>
        </Link>
      ) : (
        <span />
      )}
      {next ? (
        <Link
          to='/docs/$slug'
          params={{ slug: next.slug }}
          className='ynd-pager__link ynd-pager__link--next'
        >
          <span className='ynd-pager__label'>
            {t('Next')}
            <ArrowRight
              className='size-3.5'
              strokeWidth={1.6}
              aria-hidden='true'
            />
          </span>
          <span className='ynd-pager__title'>{next.title}</span>
        </Link>
      ) : (
        <span />
      )}
    </nav>
  )
}

/**
 * 内置文档站（/docs 与 /docs/$slug）。
 *
 * 沿用首页的 DSH 设计语言：根容器复用 .ynl 令牌与按钮，文档页不带动效背景，
 * 正文区保持干净的底色与发丝分割线，桌面三栏（导航 / 文章 / 本页目录），
 * 小屏收成可折叠的文档目录。所有内容在构建期以 Markdown 原样嵌入。
 */
export function DocsSite(props: DocsSiteProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const pathname = useRouterState({
    select: (state) => state.location.pathname,
  })
  const [query, setQuery] = useState('')
  const [activeSectionId, setActiveSectionId] = useState<string | null>(null)
  const mobileMenuRef = useRef<HTMLDetailsElement>(null)
  const { status } = useStatus()
  const headerModules = useMemo(
    () =>
      parseHeaderNavModulesFromStatus(status as Record<string, unknown> | null),
    [status]
  )
  const searchEnabled = headerModules.search !== false

  const page = getDocPage(props.slug)
  const origin = currentSiteOrigin()
  const trimmedQuery = query.trim()
  const hits = useMemo(() => searchDocs(query, 8), [query])
  const category = DOC_CATEGORIES.find((item) => item.id === page?.category)
  const showToc = Boolean(page && page.slug !== 'overview')
  const isOverview = !page || page.slug === 'overview'

  useEffect(() => {
    if (mobileMenuRef.current) mobileMenuRef.current.open = false
  }, [pathname])

  useEffect(() => {
    if (!page || typeof IntersectionObserver === 'undefined') return
    const targets = page.sections
      .map((section) => document.querySelector<HTMLElement>(`#${section.id}`))
      .filter((target): target is HTMLElement => target !== null)
    if (targets.length === 0) return
    const observer = new IntersectionObserver(
      (entries) => {
        const visible = entries
          .filter((entry) => entry.isIntersecting)
          .sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top)
        if (visible[0]) setActiveSectionId(visible[0].target.id)
      },
      { rootMargin: '-96px 0px -60% 0px', threshold: [0, 1] }
    )
    targets.forEach((target) => observer.observe(target))
    return () => observer.disconnect()
  }, [page])

  const handleTocClick = (
    event: ReactMouseEvent<HTMLAnchorElement>,
    sectionId: string
  ) => {
    event.preventDefault()
    const target = document.querySelector<HTMLElement>(`#${sectionId}`)
    if (!target) return
    target.scrollIntoView({ behavior: 'smooth', block: 'start' })
    setActiveSectionId(sectionId)
    window.history.replaceState(null, '', `#${sectionId}`)
  }

  const currentSectionId =
    activeSectionId &&
    page?.sections.some((section) => section.id === activeSectionId)
      ? activeSectionId
      : (page?.sections[0]?.id ?? null)

  const submitSearch = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const first = hits[0]
    if (!first) return
    setQuery('')
    navigate({
      to: '/docs/$slug',
      params: { slug: first.page.slug },
      hash: first.section?.id,
    })
  }

  return (
    <PublicLayout showMainContainer={false}>
      <div className='ynl ynd'>
        <section className='ynd-hero' id='docs-top'>
          <div className='ynl__shell ynd-hero__grid'>
            <div className='ynd-hero__copy'>
              <span className='ynl-eyebrow'>{t('Documentation')}</span>
              <h1 className='ynd-hero__title'>{t('Documentation Center')}</h1>
              <p className='ynd-hero__desc'>
                {t('Getting started guide and API reference.')}
              </p>
            </div>

            {searchEnabled ? (
              <form
                className='ynd-search'
                role='search'
                onSubmit={submitSearch}
              >
                <label className='ynd-search__field'>
                  <Search
                    className='size-4 shrink-0'
                    strokeWidth={1.6}
                    aria-hidden='true'
                  />
                  <input
                    type='search'
                    value={query}
                    onChange={(event) => setQuery(event.target.value)}
                    onKeyDown={(event) => {
                      if (event.key === 'Escape') setQuery('')
                    }}
                    placeholder={t('Search documentation')}
                    aria-label={t('Search documentation')}
                    className='ynd-search__input'
                    autoComplete='off'
                  />
                </label>

                {trimmedQuery ? (
                  <div className='ynd-search__results' aria-live='polite'>
                    {hits.length > 0 ? (
                      <>
                        <p className='ynd-search__results-label'>
                          {t('Search results')}
                        </p>
                        <ul className='ynd-search__list'>
                          {hits.map((hit) => (
                            <li
                              key={`${hit.page.slug}:${hit.section?.id ?? 'page'}`}
                            >
                              <Link
                                to='/docs/$slug'
                                params={{ slug: hit.page.slug }}
                                hash={hit.section?.id}
                                className='ynd-search__result'
                                onClick={() => setQuery('')}
                              >
                                <span className='ynd-search__result-title'>
                                  {hit.page.title}
                                  {hit.section ? ` · ${hit.section.title}` : ''}
                                </span>
                                <span className='ynd-search__result-excerpt'>
                                  {hit.excerpt}
                                </span>
                              </Link>
                            </li>
                          ))}
                        </ul>
                      </>
                    ) : (
                      <p className='ynd-search__empty'>
                        {t('No matching documents')}
                      </p>
                    )}
                  </div>
                ) : null}
              </form>
            ) : null}
          </div>
        </section>

        <div
          className={cn(
            'ynl__shell ynd-layout',
            isOverview && 'ynd-layout--overview'
          )}
        >
          <aside className='ynd-sidebar'>
            <DocsNavigation activeSlug={page?.slug ?? null} />
          </aside>

          <main className='ynd-main'>
            <details ref={mobileMenuRef} className='ynd-mobile-nav'>
              <summary className='ynd-mobile-nav__summary'>
                {t('Documentation menu')}
              </summary>
              <DocsNavigation
                activeSlug={page?.slug ?? null}
                onNavigate={() => {
                  if (mobileMenuRef.current) mobileMenuRef.current.open = false
                }}
              />
            </details>

            {page ? (
              <article className='ynd-article'>
                <p className='ynd-breadcrumb'>
                  <span>{t('Docs')}</span>
                  {category ? (
                    <>
                      <span aria-hidden='true'>/</span>
                      <span>{category.title}</span>
                    </>
                  ) : null}
                </p>
                <h1 className='ynd-title'>{page.title}</h1>
                <p className='ynd-lead'>{page.description}</p>

                <div className='ynd-sections'>
                  {page.sections.map((section) => (
                    <section
                      key={section.id}
                      id={section.id}
                      className='ynd-section'
                    >
                      <h2>{section.title}</h2>
                      <Markdown className='ynd-markdown'>
                        {applyDocTokens(section.body, origin)}
                      </Markdown>
                    </section>
                  ))}
                </div>

                {page.slug === 'overview' ? <DocCategoryCards /> : null}
                <DocsPager page={page} />
              </article>
            ) : (
              <article className='ynd-article ynd-not-found'>
                <p className='ynd-breadcrumb'>
                  <span>{t('Docs')}</span>
                </p>
                <h1 className='ynd-title'>{t('Document not found')}</h1>
                <p className='ynd-lead'>
                  {t(
                    'The document you requested does not exist or has been moved.'
                  )}
                </p>
                <Link to='/docs' className='ynl-btn ynl-btn--ink'>
                  <ArrowLeft
                    className='size-4'
                    strokeWidth={1.8}
                    aria-hidden='true'
                  />
                  {t('Back to documentation home')}
                </Link>
              </article>
            )}
          </main>

          {showToc && page ? (
            <aside className='ynd-toc' aria-label={t('On this page')}>
              <p className='ynd-toc__title'>{t('On this page')}</p>
              <nav className='ynd-toc__nav'>
                {page.sections.map((section) => (
                  <a
                    key={section.id}
                    href={`#${section.id}`}
                    className={cn(
                      'ynd-toc__link',
                      currentSectionId === section.id && 'is-active'
                    )}
                    aria-current={
                      currentSectionId === section.id ? 'location' : undefined
                    }
                    onClick={(event) => handleTocClick(event, section.id)}
                  >
                    {section.title}
                  </a>
                ))}
              </nav>
              <a href='#docs-top' className='ynd-toc__top'>
                {t('Back to top')}
              </a>
            </aside>
          ) : null}
        </div>
      </div>
      <Footer className='ynl-footer' mergedCopyright />
    </PublicLayout>
  )
}

export default DocsSite
