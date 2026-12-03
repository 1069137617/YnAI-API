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

/** 生效动作代码对应的 i18n 键；未收录的代码原样展示。 */
const ACTION_LABELS: Record<string, string> = {
  login: 'Login',
  register: 'Sign up',
  send_email: 'Verification email',
  reset_password: 'Password reset',
}

/** 拒绝原因代码对应的 i18n 键；未收录的代码原样展示。 */
const REASON_LABELS: Record<string, string> = {
  missing: 'No token',
  ip_mismatch: 'IP mismatch',
  reused: 'Already used',
  expired: 'Expired',
  insufficient_work: 'Insufficient work',
  attempts_exceeded: 'Too many attempts',
}

type WAFHumanCheckBreakdownProps = {
  stats: WAFHumanCheckStats
}

/** 按动作与按原因的分布表；某一侧没有数据就不渲染该表。 */
export function WAFHumanCheckBreakdown(props: WAFHumanCheckBreakdownProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const stats = props.stats

  return (
    <div className='grid gap-4 lg:grid-cols-2'>
      {stats.by_action.length > 0 ? (
        <Table>
          <TableHeader>
            <TableRow className='bg-muted/40 hover:bg-muted/40'>
              <TableHead className='h-9 text-xs'>{t('Action')}</TableHead>
              <TableHead className='h-9 text-right text-xs'>
                {t('Passed')}
              </TableHead>
              <TableHead className='h-9 text-right text-xs'>
                {t('Rejected')}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {stats.by_action.map((row) => (
              <TableRow key={row.action}>
                <TableCell className='text-xs'>
                  {t(ACTION_LABELS[row.action] ?? row.action)}
                </TableCell>
                <TableCell className='text-right text-xs tabular-nums'>
                  {formatNumber(row.passed, locale)}
                </TableCell>
                <TableCell className='text-right text-xs tabular-nums'>
                  {formatNumber(row.rejected, locale)}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      ) : null}

      {stats.by_reason.length > 0 ? (
        <Table>
          <TableHeader>
            <TableRow className='bg-muted/40 hover:bg-muted/40'>
              <TableHead className='h-9 text-xs'>{t('Reason')}</TableHead>
              <TableHead className='h-9 text-right text-xs'>
                {t('Count')}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {stats.by_reason.map((row) => (
              <TableRow key={row.reason}>
                <TableCell className='text-xs'>
                  {t(REASON_LABELS[row.reason] ?? row.reason)}
                </TableCell>
                <TableCell className='text-right text-xs tabular-nums'>
                  {formatNumber(row.count, locale)}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      ) : null}
    </div>
  )
}
