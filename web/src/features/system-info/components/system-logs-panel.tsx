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
import {
  ArrowDownToLine,
  ChevronDown,
  ChevronRight,
  Copy,
  Eraser,
  Pause,
  Play,
  RotateCw,
  Search,
  SlidersHorizontal,
  Terminal,
} from 'lucide-react'
import {
  memo,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import {
  Popover,
  PopoverContent,
  PopoverHeader,
  PopoverTitle,
  PopoverTrigger,
} from '@/components/ui/popover'
import { cn } from '@/lib/utils'

import {
  formatLatency,
  prettifyMessage,
  summarizeLogMessage,
} from '../log-format'
import { MAX_RENDERED_LINES, visibleLogWindow } from '../log-window'
import type { SystemLogLine } from '../types'
import {
  useSystemLogStream,
  type SystemLogStreamStatus,
} from '../use-system-log-stream'

// 一次追加超过这个距离就不再逐帧滚动，直接落到最新一行：这种量级的日志
// 本来就看不清，慢慢滑过去只会让人眼花。
const MAX_SMOOTH_SCROLL_PX = 480

type ScrollAnchor = {
  element: Element
  top: number
  scrollTop: number
}

function prefersReducedMotion() {
  if (typeof window === 'undefined' || !window.matchMedia) return false
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches
}

function scrollElementTo(element: HTMLElement, top: number, smooth: boolean) {
  if (typeof element.scrollTo === 'function') {
    element.scrollTo({ top, behavior: smooth ? 'smooth' : 'auto' })
    return
  }
  element.scrollTop = top
}

type LevelGroup = 'info' | 'warn' | 'error' | 'debug' | 'gin' | 'sys' | 'other'

const LEVEL_GROUPS: LevelGroup[] = [
  'info',
  'warn',
  'error',
  'debug',
  'gin',
  'sys',
  'other',
]

const GROUP_LABEL: Record<LevelGroup, string> = {
  info: 'INFO',
  warn: 'WARN',
  error: 'ERR',
  debug: 'DEBUG',
  gin: 'GIN',
  sys: 'SYS',
  other: 'OTHER',
}

// 只给级别标签和状态码上色，正文保持前景色：整行上色会很像终端彩虹，
// 与后台的卡片风格不统一。所有颜色都走主题色，浅色/深色模式都成立。
const GROUP_TEXT: Record<LevelGroup, string> = {
  info: 'text-emerald-600 dark:text-emerald-400',
  warn: 'text-amber-600 dark:text-amber-400',
  error: 'text-destructive',
  debug: 'text-muted-foreground',
  gin: 'text-muted-foreground',
  sys: 'text-sky-600 dark:text-sky-400',
  other: 'text-muted-foreground',
}

function levelGroupOf(level: string): LevelGroup {
  switch (level.toUpperCase()) {
    case 'INFO':
      return 'info'
    case 'WARN':
      return 'warn'
    case 'ERR':
    case 'ERROR':
    case 'FATAL':
      return 'error'
    case 'DEBUG':
      return 'debug'
    case 'GIN':
      return 'gin'
    case 'SYS':
      return 'sys'
    default:
      return 'other'
  }
}

function statusTone(status?: number) {
  if (!status) return 'bg-muted text-muted-foreground'
  if (status >= 500) return 'bg-destructive/10 text-destructive'
  if (status >= 400) return 'bg-amber-500/10 text-amber-600 dark:text-amber-400'
  if (status >= 300) return 'bg-sky-500/10 text-sky-600 dark:text-sky-400'
  if (status >= 200) {
    return 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
  }
  return 'bg-muted text-muted-foreground'
}

function shortRequestID(requestID?: string) {
  if (!requestID) return ''
  // 请求号前段是时间戳，只有尾部随机串有定位价值。
  return requestID.length > 10 ? `…${requestID.slice(-8)}` : requestID
}

function formatLogTime(ts?: string) {
  if (!ts) return ''
  // 后端固定 `2006/01/02 - 15:04:05`，面板里只留时分秒。
  return ts.length > 8 ? ts.slice(-8) : ts
}

// 默认一行显示，超过这个长度才给展开按钮；展开前用 CSS 截断，不用截字符串，
// 保证搜索命中的高亮不会被提前切掉。
const EXPANDABLE_MESSAGE_CHARS = 72

function matchesQuery(line: SystemLogLine, query: string) {
  if (line.message.toLowerCase().includes(query)) return true
  if (line.level.toLowerCase().includes(query)) return true
  if (line.request_id?.toLowerCase().includes(query)) return true
  if (line.tag?.toLowerCase().includes(query)) return true
  if (line.ip?.toLowerCase().includes(query)) return true
  if (line.status && String(line.status).includes(query)) return true
  return false
}

function HighlightedText({ text, query }: { text: string; query: string }) {
  if (!query) return text
  const haystack = text.toLowerCase()
  const needle = query.toLowerCase()
  const parts: ReactNode[] = []
  let cursor = 0
  let found = haystack.indexOf(needle)
  while (found !== -1) {
    if (found > cursor) parts.push(text.slice(cursor, found))
    parts.push(
      <mark
        key={`match-${found}`}
        className='rounded bg-amber-400/40 px-0.5 text-inherit'
      >
        {text.slice(found, found + needle.length)}
      </mark>
    )
    cursor = found + needle.length
    found = haystack.indexOf(needle, cursor)
  }
  if (cursor < text.length) parts.push(text.slice(cursor))
  return parts
}

const LogRow = memo(function LogRow({
  line,
  query,
}: {
  line: SystemLogLine
  query: string
}) {
  const { t } = useTranslation()
  const [expanded, setExpanded] = useState(false)
  const group = levelGroupOf(line.level)
  const time = formatLogTime(line.ts)
  const latency = formatLatency(line.latency)
  const expandable = line.message.length > EXPANDABLE_MESSAGE_CHARS
  const message = useMemo(
    () =>
      expanded
        ? prettifyMessage(line.message)
        : summarizeLogMessage(line.message),
    [expanded, line.message]
  )

  return (
    <div
      className={cn(
        'group hover:bg-accent/40 flex items-start gap-1.5 rounded-sm border-l-2 border-l-transparent py-[3px] pr-2 pl-[6px]',
        group === 'error' && 'border-l-destructive/60',
        group === 'warn' && 'border-l-amber-500/60'
      )}
    >
      <span className='text-muted-foreground/70 w-[58px] shrink-0 tabular-nums select-none'>
        {time || '--:--:--'}
      </span>
      <span
        className={cn(
          'w-[42px] shrink-0 text-[10px] leading-[19px] font-semibold tracking-wider uppercase select-none',
          GROUP_TEXT[group]
        )}
      >
        {line.level || 'LOG'}
      </span>
      <span className='w-[36px] shrink-0'>
        {line.status ? (
          <span
            className={cn(
              'mt-[2px] inline-flex h-[16px] items-center rounded px-1.5 text-[10px] leading-none font-semibold tabular-nums',
              statusTone(line.status)
            )}
          >
            {line.status}
          </span>
        ) : null}
      </span>
      <span className='hidden w-[52px] shrink-0 md:block'>
        {line.tag ? (
          <span className='border-border text-muted-foreground mt-[1px] inline-block max-w-full truncate rounded border px-1 text-[10px] leading-[15px]'>
            {line.tag}
          </span>
        ) : null}
      </span>
      <span
        className='text-muted-foreground/60 hidden w-[68px] shrink-0 truncate text-[11px] leading-[19px] tabular-nums select-none sm:block'
        title={line.request_id}
      >
        {shortRequestID(line.request_id)}
      </span>
      <span className='w-4 shrink-0'>
        {expandable ? (
          <button
            type='button'
            onClick={() => setExpanded((current) => !current)}
            aria-expanded={expanded}
            aria-label={expanded ? t('Collapse') : t('Expand')}
            title={expanded ? t('Collapse') : t('Expand')}
            className='text-muted-foreground/50 hover:bg-accent hover:text-foreground focus-visible:ring-ring mt-[1px] inline-flex size-4 items-center justify-center rounded opacity-60 transition group-hover:opacity-100 focus-visible:ring-1 focus-visible:outline-none'
          >
            {expanded ? (
              <ChevronDown className='size-3' aria-hidden='true' />
            ) : (
              <ChevronRight className='size-3' aria-hidden='true' />
            )}
          </button>
        ) : null}
      </span>
      <div className='min-w-0 flex-1'>
        {expanded ? (
          <div className='bg-background/60 border-border mt-0.5 rounded-sm border-l-2 py-1 pr-2 pl-2'>
            <div className='text-foreground/85 break-words whitespace-pre-wrap'>
              <HighlightedText text={message} query={query} />
            </div>
          </div>
        ) : (
          <div className='text-foreground/85 truncate'>
            <HighlightedText text={message} query={query} />
          </div>
        )}
      </div>
      <span className='text-muted-foreground/70 hidden w-[64px] shrink-0 text-right text-[11px] leading-[19px] tabular-nums select-none sm:block'>
        {latency}
      </span>
      <span
        className='text-muted-foreground/50 hidden w-[104px] shrink-0 truncate text-right text-[11px] leading-[19px] select-none lg:block'
        title={line.ip}
      >
        {line.ip}
      </span>
    </div>
  )
})

const STATUS_STYLE: Record<
  SystemLogStreamStatus,
  { dot: string; text: string; pulse: boolean }
> = {
  live: {
    dot: 'bg-emerald-500',
    text: 'text-emerald-600 dark:text-emerald-400',
    pulse: true,
  },
  connecting: {
    dot: 'bg-amber-500',
    text: 'text-amber-600 dark:text-amber-400',
    pulse: true,
  },
  reconnecting: {
    dot: 'bg-amber-500',
    text: 'text-amber-600 dark:text-amber-400',
    pulse: true,
  },
  polling: {
    dot: 'bg-sky-500',
    text: 'text-sky-600 dark:text-sky-400',
    pulse: true,
  },
  paused: { dot: 'bg-zinc-400', text: 'text-muted-foreground', pulse: false },
  error: { dot: 'bg-rose-500', text: 'text-destructive', pulse: false },
}

const STATUS_LABEL: Record<SystemLogStreamStatus, string> = {
  live: 'Live',
  connecting: 'Connecting…',
  reconnecting: 'Reconnecting…',
  polling: 'Polling',
  paused: 'Paused',
  error: 'Disconnected',
}

export function SystemLogsPanel() {
  const { t } = useTranslation()
  const [enabled, setEnabled] = useState(true)
  const [autoFollow, setAutoFollow] = useState(true)
  const [unseen, setUnseen] = useState(0)
  const [query, setQuery] = useState('')
  const [levelFilter, setLevelFilter] = useState<Set<LevelGroup>>(
    () => new Set(LEVEL_GROUPS)
  )

  const { lines, status, node, version, dropped, clear, reconnect } =
    useSystemLogStream(enabled)

  const normalizedQuery = query.trim().toLowerCase()

  const visibleLines = useMemo(
    () =>
      lines.filter((line) => {
        if (!levelFilter.has(levelGroupOf(line.level))) {
          return false
        }
        if (normalizedQuery && !matchesQuery(line, normalizedQuery)) {
          return false
        }
        return true
      }),
    [lines, levelFilter, normalizedQuery]
  )

  const displayedLines = useMemo(
    () => visibleLogWindow(visibleLines, autoFollow),
    [visibleLines, autoFollow]
  )

  const scrollRef = useRef<HTMLDivElement>(null)
  const contentRef = useRef<HTMLDivElement>(null)
  const previousCountRef = useRef(0)
  const renderedCountRef = useRef(0)
  const lastScrollTopRef = useRef(0)
  const scrollAnchorRef = useRef<ScrollAnchor | null>(null)

  // 自动跟随时贴住底部；用户往上翻就暂停跟随并累计"新日志"数量。
  useEffect(() => {
    const total = visibleLines.length
    const previous = previousCountRef.current
    previousCountRef.current = total
    if (total > previous && !autoFollow) {
      setUnseen((count) => count + (total - previous))
    }
  }, [visibleLines.length, autoFollow])

  // 跟随滚动用真正的滚动（而不是给内容加 transform 位移），顶部不会露出
  // 空白；平滑滚动让新日志把旧日志"推"上去，而不是整块瞬移。
  // 不跟随时反过来，把视线锚在正在看的那几行上：顶部行被裁掉时同步挪
  // scrollTop，历史视图就不会自己往上跑。
  useLayoutEffect(() => {
    const scroller = scrollRef.current
    const content = contentRef.current
    if (!scroller || !content) {
      renderedCountRef.current = 0
      scrollAnchorRef.current = null
      return
    }

    const maxScrollTop = Math.max(
      0,
      scroller.scrollHeight - scroller.clientHeight
    )
    const hadLines = renderedCountRef.current > 0
    renderedCountRef.current = content.childElementCount

    if (autoFollow) {
      scrollAnchorRef.current = null
      const distance = maxScrollTop - scroller.scrollTop
      if (distance <= 0) return
      const smooth =
        hadLines &&
        distance <= MAX_SMOOTH_SCROLL_PX &&
        !prefersReducedMotion()
      scrollElementTo(scroller, maxScrollTop, smooth)
      return
    }

    const anchor = scrollAnchorRef.current
    if (anchor?.element.isConnected) {
      const moved = anchor.element.getBoundingClientRect().top - anchor.top
      const scrolled = scroller.scrollTop - anchor.scrollTop
      const layoutShift = moved + scrolled
      if (Math.abs(layoutShift) > 0.5) {
        scroller.scrollTop += layoutShift
      }
    }
    const viewportTop = scroller.getBoundingClientRect().top
    const nextAnchor = [...content.children].find(
      (child) => child.getBoundingClientRect().bottom > viewportTop + 1
    )
    scrollAnchorRef.current = nextAnchor
      ? {
          element: nextAnchor,
          top: nextAnchor.getBoundingClientRect().top,
          scrollTop: scroller.scrollTop,
        }
      : null
  }, [displayedLines, autoFollow])

  const handleScroll = useCallback(() => {
    const element = scrollRef.current
    if (!element) return
    const previousTop = lastScrollTopRef.current
    lastScrollTopRef.current = element.scrollTop

    const distanceToBottom =
      element.scrollHeight - element.scrollTop - element.clientHeight
    if (distanceToBottom < 32) {
      setAutoFollow(true)
      setUnseen(0)
      return
    }
    // 跟随滚动只会把 scrollTop 往前推，位置往回走就一定是用户（滚轮、触摸、
    // 滚动条都算）。这样平滑滚动途中的中间位置、点一下日志行本身，都不会
    // 被误判成"用户往上翻"。
    if (element.scrollTop + 2 < previousTop) setAutoFollow(false)
  }, [])

  const jumpToLatest = useCallback(() => {
    const element = scrollRef.current
    if (element) {
      scrollElementTo(
        element,
        element.scrollHeight - element.clientHeight,
        !prefersReducedMotion()
      )
    }
    setAutoFollow(true)
    setUnseen(0)
  }, [])

  const toggleEnabled = useCallback(() => {
    setEnabled((current) => {
      if (!current) {
        setAutoFollow(true)
        setUnseen(0)
      }
      return !current
    })
  }, [])

  const handleClear = useCallback(() => {
    clear()
    previousCountRef.current = 0
    renderedCountRef.current = 0
    scrollAnchorRef.current = null
    setUnseen(0)
  }, [clear])

  const handleCopy = useCallback(async () => {
    if (displayedLines.length === 0) return
    const text = displayedLines
      .map((line) =>
        [
          formatLogTime(line.ts),
          line.level || 'LOG',
          line.status ? String(line.status) : '',
          line.message,
        ]
          .filter(Boolean)
          .join(' ')
      )
      .join('\n')
    try {
      await navigator.clipboard.writeText(text)
      toast.success(t('Copied'))
    } catch {
      toast.error(t('Copy failed'))
    }
  }, [displayedLines, t])

  const toggleLevel = useCallback((group: LevelGroup) => {
    setLevelFilter((current) => {
      const next = new Set(current)
      if (next.has(group)) next.delete(group)
      else next.add(group)
      return next
    })
  }, [])

  const statusStyle = STATUS_STYLE[status]

  return (
    <section className='bg-card overflow-hidden rounded-lg border shadow-xs'>
      <div className='flex flex-col gap-3 border-b px-4 py-3 sm:px-5'>
        <div className='flex flex-row items-start justify-between gap-3'>
          <div className='flex min-w-0 items-center gap-2'>
            <span className='bg-muted text-muted-foreground inline-flex size-7 shrink-0 items-center justify-center rounded-md'>
              <Terminal className='size-4' aria-hidden='true' />
            </span>
            <div className='min-w-0'>
              <div className='flex min-w-0 items-center gap-2'>
                <h3 className='text-sm font-semibold'>{t('Live Logs')}</h3>
                <span
                  className={cn(
                    'inline-flex shrink-0 items-center gap-1.5 text-[11px] font-medium',
                    statusStyle.text
                  )}
                  aria-live='polite'
                >
                  <span className='relative flex size-1.5'>
                    {statusStyle.pulse ? (
                      <span
                        className={cn(
                          'absolute inline-flex size-full animate-ping rounded-full opacity-75',
                          statusStyle.dot
                        )}
                      />
                    ) : null}
                    <span
                      className={cn(
                        'relative inline-flex size-1.5 rounded-full',
                        statusStyle.dot
                      )}
                    />
                  </span>
                  {t(STATUS_LABEL[status])}
                </span>
                {node ? (
                  <Badge
                    variant='outline'
                    className='max-w-[18ch] shrink-0 truncate font-mono text-[10px]'
                    title={node}
                  >
                    {node}
                  </Badge>
                ) : null}
              </div>
              <p className='text-muted-foreground mt-0.5 truncate text-xs'>
                {t(
                  'Server log stream from this instance, pushed in real time.'
                )}
              </p>
            </div>
          </div>

          <div className='flex shrink-0 flex-wrap items-center justify-end gap-1.5'>
            <div className='relative'>
              <Search
                className='text-muted-foreground pointer-events-none absolute top-1/2 left-2 size-3.5 -translate-y-1/2'
                aria-hidden='true'
              />
              <Input
                value={query}
                onChange={(event) => setQuery(event.target.value)}
                placeholder={t('Search logs')}
                aria-label={t('Search logs')}
                className='h-7 w-40 pl-7 text-xs'
              />
            </div>
            <Popover>
              <PopoverTrigger
                render={
                  <Button
                    type='button'
                    variant='outline'
                    size='icon-sm'
                    aria-label={t('Filter levels')}
                    title={t('Filter levels')}
                  />
                }
              >
                <SlidersHorizontal aria-hidden='true' />
              </PopoverTrigger>
              <PopoverContent align='end' className='w-56'>
                <PopoverHeader>
                  <PopoverTitle className='text-sm'>
                    {t('Filter levels')}
                  </PopoverTitle>
                </PopoverHeader>
                <div className='space-y-1'>
                  {LEVEL_GROUPS.map((group) => (
                    <label
                      key={group}
                      className='hover:bg-muted flex cursor-pointer items-center gap-2 rounded-md px-1.5 py-1 text-xs'
                    >
                      <Checkbox
                        checked={levelFilter.has(group)}
                        onCheckedChange={() => toggleLevel(group)}
                      />
                      <span
                        className={cn(
                          'font-mono text-[11px] font-semibold tracking-wider uppercase',
                          GROUP_TEXT[group]
                        )}
                      >
                        {GROUP_LABEL[group]}
                      </span>
                    </label>
                  ))}
                </div>
                <div className='mt-2 flex items-center justify-end gap-2 border-t pt-2'>
                  <Button
                    type='button'
                    variant='ghost'
                    size='xs'
                    onClick={() => setLevelFilter(new Set(LEVEL_GROUPS))}
                  >
                    {t('Select all')}
                  </Button>
                  <Button
                    type='button'
                    variant='ghost'
                    size='xs'
                    onClick={() => setLevelFilter(new Set())}
                  >
                    {t('Clear all')}
                  </Button>
                </div>
              </PopoverContent>
            </Popover>
            <Button
              type='button'
              variant='outline'
              size='sm'
              onClick={toggleEnabled}
              aria-label={enabled ? t('Pause') : t('Resume')}
            >
              {enabled ? (
                <Pause data-icon='inline-start' aria-hidden='true' />
              ) : (
                <Play data-icon='inline-start' aria-hidden='true' />
              )}
              {enabled ? t('Pause') : t('Resume')}
            </Button>
            <Button
              type='button'
              variant='outline'
              size='icon-sm'
              onClick={reconnect}
              aria-label={t('Reconnect')}
              title={t('Reconnect')}
            >
              <RotateCw aria-hidden='true' />
            </Button>
            <Button
              type='button'
              variant='outline'
              size='icon-sm'
              onClick={handleClear}
              aria-label={t('Clear')}
              title={t('Clear')}
            >
              <Eraser aria-hidden='true' />
            </Button>
            <Button
              type='button'
              variant='outline'
              size='icon-sm'
              onClick={() => void handleCopy()}
              aria-label={t('Copy')}
              title={t('Copy')}
              disabled={displayedLines.length === 0}
            >
              <Copy aria-hidden='true' />
            </Button>
          </div>
        </div>
      </div>

      <div className='relative px-3 py-3'>
        <div
          ref={scrollRef}
          data-slot='log-scroll'
          onScroll={handleScroll}
          // 可聚焦，键盘也能滚动这个区域；滚动跟随由面板自己管，
          // 关掉浏览器的滚动锚定，免得它和锚点补偿互相打架。
          tabIndex={0}
          className={cn(
            'border-border bg-muted/20 h-[26rem] overflow-x-hidden overflow-y-auto overscroll-contain rounded-md border py-2 font-mono text-[12px] leading-[1.6] selection:bg-sky-500/25 [overflow-anchor:none] focus-visible:ring-ring/40 focus-visible:ring-2 focus-visible:ring-inset focus-visible:outline-none',
            // 悬浮的“跳到最新”按钮占住底部，留出空间避免挡住最后几行。
            !autoFollow && 'pb-12'
          )}
        >
          {displayedLines.length === 0 ? (
            <div className='text-muted-foreground flex h-full items-center justify-center text-xs'>
              {enabled
                ? t('Waiting for log output…')
                : t('Live stream is paused.')}
            </div>
          ) : (
            <div ref={contentRef}>
              {displayedLines.map((line) => (
                <LogRow key={line.seq} line={line} query={normalizedQuery} />
              ))}
            </div>
          )}
        </div>

        {!autoFollow ? (
          <Button
            type='button'
            size='sm'
            className='absolute bottom-6 left-1/2 h-7 -translate-x-1/2 rounded-full px-3 text-[11px] shadow-lg'
            onClick={jumpToLatest}
          >
            <ArrowDownToLine data-icon='inline-start' aria-hidden='true' />
            {unseen > 0
              ? t('{{count}} new lines', { count: unseen })
              : t('Jump to latest')}
          </Button>
        ) : null}
      </div>

      <div className='text-muted-foreground flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2 text-[11px]'>
        <span className='tabular-nums'>
          {t('Showing {{visible}} of {{total}} lines', {
            visible: displayedLines.length,
            total: lines.length,
          })}
          {displayedLines.length < visibleLines.length
            ? ` · ${t('Only the latest {{count}} lines are rendered', {
                count: MAX_RENDERED_LINES,
              })}`
            : ''}
          {dropped > 0
            ? ` · ${t('Dropped {{count}} lines', { count: dropped })}`
            : ''}
        </span>
        <span className='truncate font-mono'>
          {version ? `${version} · ` : ''}
          {t(status === 'polling' ? 'Polling' : 'WebSocket live tail')}
        </span>
      </div>
    </section>
  )
}
