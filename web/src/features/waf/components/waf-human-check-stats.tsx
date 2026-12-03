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
import { useTranslation } from 'react-i18next'

import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import type { WAFHumanCheckStats } from '../types'
import { WAFHumanCheckBreakdown } from './waf-human-check-breakdown'

/** 拒绝最多的 IP 最多展示行数。 */
const TOP_IP_LIMIT = 5

/** 一个大数字统计块。 */
function HumanCheckStat(props: { label: string; value: string }) {
  return (
    <div className='rounded-lg border px-3 py-2'>
      <dt className='text-muted-foreground text-xs'>{props.label}</dt>
      <dd className='mt-1 text-xl font-semibold tabular-nums'>{props.value}</dd>
    </div>
  )
}

type WAFHumanCheckStatsProps = {
  stats: WAFHumanCheckStats
}

/** 人机校验统计面板：通过率总览、动作/原因分布与拒绝最多的 IP。 */
export function WAFHumanCheckStatsPanel(props: WAFHumanCheckStatsProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const stats = props.stats
  const attempts = stats.passed + stats.rejected
  const passRate =
    attempts > 0 ? `${Math.round((stats.passed / attempts) * 100)}%` : '-'
  const topIPs = stats.top_ips.slice(0, TOP_IP_LIMIT)
  const empty =
    attempts === 0 &&
    stats.by_action.length === 0 &&
    stats.by_reason.length === 0 &&
    topIPs.length === 0

  return (
    <section className='space-y-4 border-t pt-4'>
      <header className='space-y-0.5'>
        <h3 className='text-sm font-medium'>{t('Human check statistics')}</h3>
        <p className='text-muted-foreground text-xs'>{t('Last 24 hours')}</p>
      </header>

      {empty ? (
        <p className='text-muted-foreground text-sm'>
          {t('No human check data yet.')}
        </p>
      ) : (
        <>
          <dl className='grid gap-3 sm:grid-cols-3'>
            <HumanCheckStat
              label={t('Passed')}
              value={formatNumber(stats.passed, locale)}
            />
            <HumanCheckStat
              label={t('Rejected')}
              value={formatNumber(stats.rejected, locale)}
            />
            <HumanCheckStat label={t('Pass rate')} value={passRate} />
          </dl>

          <p className='text-muted-foreground text-xs'>
            {t('Recorded only')}: {formatNumber(stats.observed, locale)}
          </p>

          <WAFHumanCheckBreakdown stats={stats} />

          {topIPs.length > 0 ? (
            <div className='space-y-2'>
              <h4 className='text-xs font-medium'>{t('Top rejected IPs')}</h4>
              <Table>
                <TableHeader>
                  <TableRow className='bg-muted/40 hover:bg-muted/40'>
                    <TableHead className='h-9 text-xs'>{t('IP')}</TableHead>
                    <TableHead className='h-9 text-right text-xs'>
                      {t('Rejected')}
                    </TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {topIPs.map((row) => (
                    <TableRow key={row.ip}>
                      <TableCell className='font-mono text-xs'>
                        {row.ip || '-'}
                      </TableCell>
                      <TableCell className='text-right text-xs tabular-nums'>
                        {formatNumber(row.rejected, locale)}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          ) : null}
        </>
      )}
    </section>
  )
}
