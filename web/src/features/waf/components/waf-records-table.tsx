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
import { Eye } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { StaticDataTable } from '@/components/data-table'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { toIntlLocale } from '@/i18n/languages'
import { formatTimestampRelative, formatTimestampToDate } from '@/lib/format'

import { wafRuleLabel } from '../lib/waf'
import type { WAFRecord } from '../types'

type WAFRecordsTableProps = {
  records: WAFRecord[]
  onOpenDetail: (record: WAFRecord) => void
}

/** 拦截记录表格；匹配片段可点开查看完整信息。 */
export function WAFRecordsTable(props: WAFRecordsTableProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  return (
    <StaticDataTable tableClassName='min-w-[1120px]'>
      <TableHeader>
        <TableRow className='bg-muted/40 hover:bg-muted/40'>
          <TableHead className='h-9 w-[170px] px-4 text-xs'>
            {t('Time')}
          </TableHead>
          <TableHead className='h-9 w-[140px] text-xs'>{t('IP')}</TableHead>
          <TableHead className='h-9 min-w-[240px] text-xs'>
            {t('Request')}
          </TableHead>
          <TableHead className='h-9 w-[180px] text-xs'>{t('Rule')}</TableHead>
          <TableHead className='h-9 w-[110px] text-xs'>{t('Action')}</TableHead>
          <TableHead className='h-9 w-[80px] text-xs'>{t('Status')}</TableHead>
          <TableHead className='h-9 min-w-[220px] text-xs'>
            {t('Matched')}
          </TableHead>
          <TableHead className='h-9 w-[92px] pr-4 text-xs'>
            {t('Details')}
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {props.records.map((record) => {
          const detailText = record.matched || record.user_agent || '-'
          return (
            <TableRow key={record.id} className='hover:bg-muted/30'>
              <TableCell
                className='text-muted-foreground px-4 py-3 align-middle text-xs whitespace-nowrap'
                title={formatTimestampToDate(record.created_at)}
              >
                {formatTimestampRelative(record.created_at, 'seconds', locale)}
              </TableCell>
              <TableCell className='py-3 align-middle font-mono text-xs'>
                {record.ip || '-'}
              </TableCell>
              <TableCell className='max-w-[320px] py-3 align-middle'>
                <div className='truncate font-mono text-xs'>
                  <span className='text-muted-foreground'>{record.method}</span>{' '}
                  {record.path || '/'}
                </div>
                {record.query ? (
                  <div className='text-muted-foreground truncate font-mono text-[11px]'>
                    ?{record.query}
                  </div>
                ) : null}
              </TableCell>
              <TableCell className='max-w-[200px] py-3 align-middle'>
                <div className='truncate text-xs'>
                  {wafRuleLabel(t, record.rule_id, record.rule_name)}
                </div>
                <div className='text-muted-foreground truncate font-mono text-[11px]'>
                  {record.rule_id}
                </div>
              </TableCell>
              <TableCell className='py-3 align-middle'>
                <Badge
                  variant={
                    record.action === 'block' ? 'destructive' : 'warning'
                  }
                >
                  {record.action === 'block' ? t('Blocked') : t('Monitored')}
                </Badge>
              </TableCell>
              <TableCell className='py-3 align-middle text-xs tabular-nums'>
                {record.status || '-'}
              </TableCell>
              <TableCell className='max-w-[260px] py-3 align-middle'>
                <div className='truncate text-xs' title={detailText}>
                  {detailText}
                </div>
              </TableCell>
              <TableCell className='py-3 pr-4 align-middle'>
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  className='h-7 gap-1 px-2 text-xs'
                  onClick={() => props.onOpenDetail(record)}
                >
                  <Eye className='size-3.5' aria-hidden='true' />
                  {t('Details')}
                </Button>
              </TableCell>
            </TableRow>
          )
        })}
      </TableBody>
    </StaticDataTable>
  )
}
