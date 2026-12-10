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
import { ChevronDown, Database } from 'lucide-react'
import { useCallback, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  Popover,
  PopoverContent,
  PopoverTitle,
  PopoverTrigger,
} from '@/components/ui/popover'
import { getPerfCacheHit } from '@/features/performance-metrics/api'
import type {
  PerfCacheHitData,
  PerfCacheHitModelStat,
  PerfCacheHitPoint,
} from '@/features/performance-metrics/types'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

const CACHE_HIT_HOURS = 24
// 同一张卡片上重复打开时不必每次都重新查询。
const CACHE_HIT_STALE_MS = 5 * 60 * 1000

function formatRate(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '0%'
  return `${value.toFixed(value < 10 ? 1 : 0)}%`
}

function bucketLabel(ts: number): string {
  const date = new Date(ts * 1000)
  return `${String(date.getHours()).padStart(2, '0')}:${String(date.getMinutes()).padStart(2, '0')}`
}

// 命中率基准线：满幅柱状图里几根柱子都在高位时肉眼很难看出差距，
// 加一条 90% 参考线方便判断哪些半小时掉到了基准以下。
const CACHE_HIT_BASELINE = 90

function CacheHitBars(props: { series: PerfCacheHitPoint[] }) {
  const { t } = useTranslation()

  return (
    <div className='relative h-16'>
      <div className='flex h-full items-end gap-[2px]'>
        {props.series.map((point) => (
          <div
            key={point.ts}
            className={cn(
              'min-w-0 flex-1 rounded-t-[2px]',
              point.carried ? 'bg-primary/25' : 'bg-primary/70'
            )}
            style={{ height: `${Math.max(2, Math.min(100, point.hit_rate))}%` }}
            title={`${bucketLabel(point.ts)} · ${formatRate(point.hit_rate)}${
              point.carried
                ? ` · ${t('Carried over from the previous half hour')}`
                : ''
            }`}
          />
        ))}
      </div>
      <div
        className='pointer-events-none absolute inset-x-0 z-10'
        style={{ bottom: `${CACHE_HIT_BASELINE}%` }}
      >
        <div className='border-t border-dashed border-amber-500/70' />
        <span className='bg-popover text-muted-foreground absolute -top-3 right-0 rounded px-1 font-mono text-[9px] leading-3'>
          {CACHE_HIT_BASELINE}%
        </span>
      </div>
    </div>
  )
}

// 模型卡片标题下方的缓存命中率入口：值由模型广场批量接口预取，点开后
// 才去拉最近 24 小时的半小时走势。
export function ModelCacheHitBadge(props: {
  modelName: string
  stat?: PerfCacheHitModelStat
  className?: string
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [payload, setPayload] = useState<PerfCacheHitData['data'] | null>(null)
  const [loading, setLoading] = useState(false)
  const [failed, setFailed] = useState(false)
  const loadedAtRef = useRef(0)

  const load = useCallback(() => {
    const fresh =
      payload !== null && Date.now() - loadedAtRef.current < CACHE_HIT_STALE_MS
    if (loading || fresh) {
      return
    }
    setLoading(true)
    setFailed(false)
    return getPerfCacheHit(props.modelName, CACHE_HIT_HOURS)
      .then(requireServerSuccess)
      .then((response) => {
        setPayload(response.data)
        loadedAtRef.current = Date.now()
      })
      .catch(() => setFailed(true))
      .finally(() => setLoading(false))
  }, [loading, payload, props.modelName])

  const handleOpenChange = (next: boolean) => {
    setOpen(next)
    if (next) {
      load()
    }
  }

  // 批量接口的汇总值先顶上，点开拿到明细后以明细为准（两者口径相同）。
  const detailRate =
    payload !== null && payload.has_data ? payload.avg_hit_rate : null
  const hasData = detailRate !== null || props.stat !== undefined
  const avgHitRate = detailRate ?? props.stat?.hit_rate ?? 0
  // 序列已铺到当前半小时；最后一项就是最近一次统计（无请求时沿用上一次的值）。
  const series = payload?.series ?? []
  const latestHitRate = series.at(-1)?.hit_rate ?? 0

  let body
  if (loading) {
    body = (
      <div className='text-muted-foreground flex h-24 items-center justify-center text-xs'>
        {t('Loading')}
      </div>
    )
  } else if (failed) {
    body = (
      <div className='text-muted-foreground flex h-24 items-center justify-center text-xs'>
        {t('Failed to load')}
      </div>
    )
  } else if (!hasData) {
    body = (
      <div className='flex h-24 flex-col items-center justify-center gap-1 text-center'>
        <span className='text-sm font-medium'>
          {t('No cache statistics yet')}
        </span>
        <span className='text-muted-foreground text-[11px]'>
          {t('Statistics every 30 minutes')}
        </span>
      </div>
    )
  } else {
    body = (
      <>
        <div className='flex items-end gap-2'>
          <span className='font-mono text-2xl leading-none font-semibold tabular-nums'>
            {formatRate(avgHitRate)}
          </span>
          <span className='text-muted-foreground pb-0.5 text-[11px]'>
            {t('Latest statistic')}{' '}
            <span className='text-foreground font-mono font-semibold'>
              {formatRate(latestHitRate)}
            </span>
          </span>
        </div>
        <CacheHitBars series={payload?.series ?? []} />
        {/* 这句话里的 1 万 token 与后端 controller/perf_cache_hit.go 的 cacheHitMinInputTokens 一致。 */}
        <p className='text-muted-foreground text-[10px] leading-4'>
          {t(
            'Statistics every 30 minutes; idle half hours reuse the previous value.'
          )}{' '}
          {t('Requests with fewer than 10,000 input tokens are not counted.')}
        </p>
      </>
    )
  }

  return (
    <Popover open={open} onOpenChange={handleOpenChange}>
      <PopoverTrigger
        className={cn(
          'text-muted-foreground hover:text-foreground hover:border-foreground/30 focus-visible:ring-ring inline-flex shrink-0 items-center gap-1 rounded-md border border-dashed px-1.5 py-0.5 text-[11px] leading-4 transition-colors focus-visible:ring-1 focus-visible:outline-none',
          props.className
        )}
      >
        <Database className='size-3' />
        <span>
          {hasData
            ? `${t('Cache hit rate')} ${formatRate(avgHitRate)}`
            : t('Cache hit rate')}
        </span>
        <ChevronDown className='size-3 opacity-60' />
      </PopoverTrigger>
      <PopoverContent align='start' sideOffset={6} className='w-72 p-3'>
        <div className='flex flex-col gap-2.5'>
          <div className='flex items-baseline justify-between gap-2'>
            <PopoverTitle className='text-xs leading-5 font-semibold'>
              {t('Average cache hit rate')}
            </PopoverTitle>
            <span className='text-muted-foreground text-[11px]'>
              {t('Last 24 hours')}
            </span>
          </div>

          {body}
        </div>
      </PopoverContent>
    </Popover>
  )
}
