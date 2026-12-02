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
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { DataTablePagination, useDataTable } from '@/components/data-table'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import { TitledCard } from '@/components/ui/titled-card'
import { useDebounce } from '@/hooks'
import { handleServerError } from '@/lib/handle-server-error'

import { clearWafRecords, listWafRecords, WAF_RECORDS_QUERY_KEY } from '../api'
import { toWafRecordQuery, WAF_BUILTIN_RULES } from '../lib/waf'
import type {
  WAFAction,
  WAFCustomRule,
  WAFRecord,
  WAFRecordFilters,
} from '../types'
import { WAFRecordDetailDialog } from './waf-record-detail-dialog'
import { WAFRecordsTable } from './waf-records-table'

/** 自动刷新间隔（毫秒）。 */
const AUTO_REFRESH_INTERVAL_MS = 10_000

/** 筛选与输入的防抖时长（毫秒）。 */
const FILTER_DEBOUNCE_MS = 300

const EMPTY_FILTERS: WAFRecordFilters = {
  rule: '',
  action: '',
  ip: '',
  path: '',
}

type WAFRecordsCardProps = {
  customRules: WAFCustomRule[]
  onCleared: () => void
}

/** 拦截记录卡片：筛选、自动刷新、分页表格与清空。 */
export function WAFRecordsCard(props: WAFRecordsCardProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [filters, setFilters] = useState<WAFRecordFilters>(EMPTY_FILTERS)
  const [ipText, setIpText] = useState('')
  const [pathText, setPathText] = useState('')
  const [autoRefresh, setAutoRefresh] = useState(false)
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const [clearOpen, setClearOpen] = useState(false)
  const [detail, setDetail] = useState<WAFRecord | null>(null)
  const debouncedIp = useDebounce(ipText, FILTER_DEBOUNCE_MS)
  const debouncedPath = useDebounce(pathText, FILTER_DEBOUNCE_MS)

  // 文本框防抖后写入筛选条件，并回到第一页。
  useEffect(() => {
    setFilters((previous) => {
      if (previous.ip === debouncedIp && previous.path === debouncedPath) {
        return previous
      }
      return { ...previous, ip: debouncedIp, path: debouncedPath }
    })
    setPagination((previous) =>
      previous.pageIndex === 0 ? previous : { ...previous, pageIndex: 0 }
    )
  }, [debouncedIp, debouncedPath])

  const query = toWafRecordQuery(
    filters,
    pagination.pageIndex + 1,
    pagination.pageSize
  )
  const recordsQuery = useQuery({
    queryKey: [...WAF_RECORDS_QUERY_KEY, query],
    queryFn: () => listWafRecords(query),
    refetchInterval: autoRefresh ? AUTO_REFRESH_INTERVAL_MS : false,
    meta: { errorToast: false },
  })
  const records = recordsQuery.data?.items ?? []
  const { table } = useDataTable({
    data: records,
    columns: [],
    totalCount: recordsQuery.data?.total ?? 0,
    manualPagination: true,
    columnFilters: [],
    pagination,
    onPaginationChange: setPagination,
    columnVisibilityStorageKey: false,
    columnSizingStorageKey: false,
    ensurePageInRange: (pageCount) => {
      if (
        recordsQuery.isSuccess &&
        !recordsQuery.isFetching &&
        pagination.pageIndex >= Math.max(1, pageCount)
      ) {
        setPagination((previous) => ({
          ...previous,
          pageIndex: Math.max(0, pageCount - 1),
        }))
      }
    },
  })

  const clearMutation = useMutation({
    mutationFn: clearWafRecords,
    meta: { errorToast: false },
    onSuccess: async (deleted) => {
      toast.success(t('Deleted {{count}} WAF records.', { count: deleted }))
      setClearOpen(false)
      setPagination((previous) => ({ ...previous, pageIndex: 0 }))
      await queryClient.invalidateQueries({ queryKey: WAF_RECORDS_QUERY_KEY })
      props.onCleared()
    },
    onError: (error) =>
      handleServerError(error, t('WAF records could not be cleared.')),
  })

  const applyFilter = (patch: Partial<WAFRecordFilters>) => {
    setFilters((previous) => ({ ...previous, ...patch }))
    setPagination((previous) => ({ ...previous, pageIndex: 0 }))
  }

  const customRuleOptions = props.customRules.filter((rule) => rule.id !== '')

  return (
    <TitledCard
      title={t('Interception records')}
      description={t(
        'Requests matched by the WAF, newest first. Records are kept for the retention period set above.'
      )}
      disableHoverEffect
    >
      <div className='space-y-3'>
        <div className='flex flex-wrap items-end gap-2'>
          <NativeSelect
            aria-label={t('Rule')}
            className='w-44'
            value={filters.rule}
            onChange={(event) => applyFilter({ rule: event.target.value })}
          >
            <NativeSelectOption value=''>{t('All rules')}</NativeSelectOption>
            {WAF_BUILTIN_RULES.map((rule) => (
              <NativeSelectOption key={rule.id} value={rule.id}>
                {t(rule.name)}
              </NativeSelectOption>
            ))}
            {customRuleOptions.map((rule) => (
              <NativeSelectOption key={rule.id} value={`custom:${rule.id}`}>
                {rule.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
          <NativeSelect
            aria-label={t('Action')}
            className='w-36'
            value={filters.action}
            onChange={(event) =>
              applyFilter({ action: event.target.value as WAFAction | '' })
            }
          >
            <NativeSelectOption value=''>{t('All actions')}</NativeSelectOption>
            <NativeSelectOption value='block'>
              {t('Blocked')}
            </NativeSelectOption>
            <NativeSelectOption value='monitor'>
              {t('Monitored')}
            </NativeSelectOption>
          </NativeSelect>
          <Input
            aria-label={t('IP')}
            className='w-40'
            placeholder={t('Filter by IP')}
            value={ipText}
            onChange={(event) => setIpText(event.target.value)}
          />
          <Input
            aria-label={t('Path')}
            className='w-48'
            placeholder={t('Filter by path')}
            value={pathText}
            onChange={(event) => setPathText(event.target.value)}
          />
          <div className='ml-auto flex flex-wrap items-center gap-2'>
            <Label htmlFor='waf-records-auto-refresh' className='text-xs'>
              {t('Auto refresh every 10s')}
            </Label>
            <Switch
              id='waf-records-auto-refresh'
              checked={autoRefresh}
              onCheckedChange={setAutoRefresh}
            />
            <Button
              type='button'
              variant='destructive'
              size='sm'
              disabled={clearMutation.isPending || !recordsQuery.data?.total}
              onClick={() => setClearOpen(true)}
            >
              <Eraser />
              {t('Clear records')}
            </Button>
          </div>
        </div>

        <div aria-busy={recordsQuery.isFetching}>
          {recordsQuery.isLoading && <Skeleton className='h-24 w-full' />}
          {recordsQuery.isError && (
            <ErrorState
              title={t('WAF records could not be loaded.')}
              description={recordsQuery.error.message}
              onRetry={() => void recordsQuery.refetch()}
            />
          )}
          {!recordsQuery.isLoading && !recordsQuery.isError && (
            <>
              {records.length > 0 ? (
                <WAFRecordsTable records={records} onOpenDetail={setDetail} />
              ) : (
                <EmptyState
                  title={t('No WAF records yet.')}
                  description={t(
                    'Matched requests will show up here once the WAF records or blocks one.'
                  )}
                  className='min-h-32'
                  bordered
                />
              )}
              <div className='mt-3'>
                <DataTablePagination table={table} compact />
              </div>
            </>
          )}
        </div>
      </div>

      <ConfirmDialog
        open={clearOpen}
        onOpenChange={(open) => {
          if (!clearMutation.isPending) setClearOpen(open)
        }}
        title={t('Clear records')}
        desc={t(
          'Delete every interception record? Statistics are recalculated from the remaining records and this cannot be undone.'
        )}
        destructive
        isLoading={clearMutation.isPending}
        confirmText={clearMutation.isPending ? t('Deleting...') : t('Delete')}
        handleConfirm={() => clearMutation.mutate()}
      />

      <WAFRecordDetailDialog
        record={detail}
        onOpenChange={(open) => {
          if (!open) setDetail(null)
        }}
      />
    </TitledCard>
  )
}
