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

import { Dialog } from '@/components/dialog'
import { formatTimestampToDate } from '@/lib/format'

import type { WAFRecord } from '../types'

type WAFRecordDetailDialogProps = {
  record: WAFRecord | null
  onOpenChange: (open: boolean) => void
}

/** 单条拦截记录的完整信息。 */
export function WAFRecordDetailDialog(props: WAFRecordDetailDialogProps) {
  const { t } = useTranslation()
  const record = props.record
  if (!record) return null

  const rows: { label: string; value: string }[] = [
    { label: t('Time'), value: formatTimestampToDate(record.created_at) },
    { label: t('IP'), value: record.ip },
    { label: t('Method'), value: record.method },
    { label: t('Path'), value: record.path },
    { label: t('Query'), value: record.query },
    { label: t('Rule'), value: `${record.rule_name} (${record.rule_id})` },
    {
      label: t('Action'),
      value: record.action === 'block' ? t('Blocked') : t('Monitored'),
    },
    { label: t('Status'), value: String(record.status) },
    { label: t('Matched'), value: record.matched },
    { label: t('User-Agent'), value: record.user_agent },
    { label: t('Host'), value: record.host },
    { label: t('Request ID'), value: record.request_id },
  ]

  return (
    <Dialog
      open
      onOpenChange={props.onOpenChange}
      title={t('Request details')}
      description={t('The record kept for this matched request.')}
    >
      <dl className='grid gap-2'>
        {rows.map((row) => (
          <div
            key={row.label}
            className='grid gap-1 sm:grid-cols-[140px_minmax(0,1fr)]'
          >
            <dt className='text-muted-foreground text-xs'>{row.label}</dt>
            <dd className='font-mono text-xs [overflow-wrap:anywhere]'>
              {row.value || '-'}
            </dd>
          </div>
        ))}
      </dl>
    </Dialog>
  )
}
