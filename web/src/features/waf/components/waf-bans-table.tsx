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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Eraser } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { StaticDataTable } from '@/components/data-table'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import {
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { formatTimestampToDate } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'

import {
  clearWafBans,
  listWafBans,
  unbanWafIp,
  WAF_BANS_QUERY_KEY,
} from '../api'

/** 封禁名单刷新间隔（毫秒）。 */
const BAN_REFRESH_INTERVAL_MS = 10_000

/** 当前生效的自动封禁名单：每 10 秒刷新，支持单个解封与整表清空。 */
export function WAFBansTable() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [clearOpen, setClearOpen] = useState(false)

  const bansQuery = useQuery({
    queryKey: WAF_BANS_QUERY_KEY,
    queryFn: listWafBans,
    refetchInterval: BAN_REFRESH_INTERVAL_MS,
    meta: { errorToast: false },
  })
  const bans = bansQuery.data?.items ?? []

  const unbanMutation = useMutation({
    mutationFn: unbanWafIp,
    meta: { errorToast: false },
    onSuccess: async () => {
      toast.success(t('IP unbanned'))
      await queryClient.invalidateQueries({ queryKey: WAF_BANS_QUERY_KEY })
    },
    onError: (error) =>
      handleServerError(error, t('The IP could not be unbanned.')),
  })

  const clearMutation = useMutation({
    mutationFn: clearWafBans,
    meta: { errorToast: false },
    onSuccess: async (removed) => {
      toast.success(t('Removed {{count}} bans.', { count: removed }))
      setClearOpen(false)
      await queryClient.invalidateQueries({ queryKey: WAF_BANS_QUERY_KEY })
    },
    onError: (error) =>
      handleServerError(error, t('The bans could not be cleared.')),
  })

  const renderBody = () => {
    if (bansQuery.isLoading) return <Skeleton className='h-24 w-full' />
    if (bansQuery.isError) {
      return (
        <ErrorState
          title={t('Bans could not be loaded.')}
          description={bansQuery.error.message}
          onRetry={() => void bansQuery.refetch()}
        />
      )
    }
    if (bans.length === 0) {
      return (
        <EmptyState
          title={t('No IP is banned right now.')}
          description={t(
            'An IP shows up here once it keeps hitting the enabled rules.'
          )}
          className='min-h-24'
          bordered
        />
      )
    }

    return (
      <StaticDataTable tableClassName='min-w-[820px]'>
        <TableHeader>
          <TableRow className='bg-muted/40 hover:bg-muted/40'>
            <TableHead className='h-9 w-[160px] px-4 text-xs'>
              {t('IP')}
            </TableHead>
            <TableHead className='h-9 w-[80px] text-xs'>{t('Hits')}</TableHead>
            <TableHead className='h-9 w-[130px] text-xs'>
              {t('Blocked during ban')}
            </TableHead>
            <TableHead className='h-9 min-w-[200px] text-xs'>
              {t('Last path')}
            </TableHead>
            <TableHead className='h-9 w-[170px] text-xs'>
              {t('Expires')}
            </TableHead>
            <TableHead className='h-9 w-[92px] pr-4 text-xs'>
              {t('Unban')}
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {bans.map((ban) => (
            <TableRow key={ban.ip} className='hover:bg-muted/30'>
              <TableCell className='px-4 py-3 align-middle font-mono text-xs'>
                {ban.ip}
              </TableCell>
              <TableCell className='py-3 align-middle text-xs tabular-nums'>
                {ban.hits}
              </TableCell>
              <TableCell className='py-3 align-middle text-xs tabular-nums'>
                {ban.blocked}
              </TableCell>
              <TableCell className='max-w-[260px] py-3 align-middle'>
                <div
                  className='text-muted-foreground truncate font-mono text-xs'
                  title={ban.last_path}
                >
                  {ban.last_path || '-'}
                </div>
              </TableCell>
              <TableCell className='text-muted-foreground py-3 align-middle text-xs whitespace-nowrap'>
                {formatTimestampToDate(ban.expires_at)}
              </TableCell>
              <TableCell className='py-3 pr-4 align-middle'>
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  className='h-7 px-2 text-xs'
                  disabled={unbanMutation.isPending}
                  onClick={() => unbanMutation.mutate(ban.ip)}
                >
                  {t('Unban')}
                </Button>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </StaticDataTable>
    )
  }

  return (
    <div className='space-y-2'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div className='flex items-center gap-2'>
          <span className='text-sm font-medium'>{t('Banned IPs')}</span>
          <Badge variant='secondary'>{bans.length}</Badge>
        </div>
        <Button
          type='button'
          variant='destructive'
          size='sm'
          disabled={clearMutation.isPending || bans.length === 0}
          onClick={() => setClearOpen(true)}
        >
          <Eraser />
          {t('Clear bans')}
        </Button>
      </div>
      <div aria-busy={bansQuery.isFetching}>{renderBody()}</div>

      <ConfirmDialog
        open={clearOpen}
        onOpenChange={(open) => {
          if (!clearMutation.isPending) setClearOpen(open)
        }}
        title={t('Clear bans')}
        desc={t(
          'Lift every auto ban now? Attack counters are reset as well and this cannot be undone.'
        )}
        destructive
        isLoading={clearMutation.isPending}
        confirmText={clearMutation.isPending ? t('Clearing...') : t('Clear')}
        handleConfirm={() => clearMutation.mutate()}
      />
    </div>
  )
}
