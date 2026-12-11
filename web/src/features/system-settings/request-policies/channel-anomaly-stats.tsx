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
import { useQuery } from '@tanstack/react-query'
import dayjs from 'dayjs'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

import { SettingsCard } from '../components/settings-card'
import { getChannelAnomalyStats } from './api'

const KIND_LABELS: Record<string, string> = {
  thinking_leak: 'Thinking written into the answer',
}

// 渠道响应异常统计：只读展示最近 7 天各渠道命中「响应体检」的次数，
// 数据由中继侧的矫正逻辑异步累计，开关仍在渠道编辑页。
export function ChannelAnomalyStatsCard() {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: ['channel-anomaly-stats', '7d'],
    queryFn: () => getChannelAnomalyStats(7),
    staleTime: 60_000,
  })

  const renderBody = () => {
    if (query.isPending) {
      return <LoadingState />
    }
    if (query.isError) {
      return (
        <ErrorState
          title={t('Failed to load response anomalies')}
          onRetry={() => void query.refetch()}
        />
      )
    }
    const stats = Array.isArray(query.data) ? query.data : []
    if (stats.length === 0) {
      return (
        <p className='text-muted-foreground text-sm'>
          {t('No response anomalies in the last seven days')}
        </p>
      )
    }
    return (
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('Channel')}</TableHead>
            <TableHead>{t('Anomaly')}</TableHead>
            <TableHead className='text-right'>{t('Count')}</TableHead>
            <TableHead className='text-right'>{t('Last seen')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {stats.map((stat) => (
            <TableRow key={`${stat.channel_id}-${stat.kind}`}>
              <TableCell className='font-medium'>
                {stat.channel_name || `#${stat.channel_id}`}
              </TableCell>
              <TableCell>
                {KIND_LABELS[stat.kind] ? t(KIND_LABELS[stat.kind]) : stat.kind}
              </TableCell>
              <TableCell className='text-right tabular-nums'>
                {stat.count}
              </TableCell>
              <TableCell className='text-muted-foreground text-right'>
                {dayjs.unix(stat.last_at).format('YYYY-MM-DD HH:mm')}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    )
  }

  return (
    <SettingsCard
      title={t('Response anomalies')}
      description={t(
        'Channels whose answers were repaired in the last seven days, counted when the relay sees the anomaly'
      )}
    >
      {renderBody()}
    </SettingsCard>
  )
}
