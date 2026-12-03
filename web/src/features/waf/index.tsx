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
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { handleServerError } from '@/lib/handle-server-error'

import {
  getWafOverview,
  getWafStats,
  updateWafSettings,
  WAF_OVERVIEW_QUERY_KEY,
  WAF_STATS_QUERY_KEY,
} from './api'
import { WAFAdvancedCard } from './components/waf-advanced-card'
import { WAFAutoBanCard } from './components/waf-auto-ban-card'
import { WAFCcCard } from './components/waf-cc-card'
import { WAFCustomRulesCard } from './components/waf-custom-rules-card'
import { WAFHumanCheckCard } from './components/waf-human-check-card'
import { WAFRecordsCard } from './components/waf-records-card'
import { WAFRulesCard } from './components/waf-rules-card'
import { WAFStatusCard } from './components/waf-status-card'
import { isWafNumbersValid, toWafPayload, toWafSettings } from './lib/waf'
import type {
  WAFCustomRule,
  WAFOverview,
  WAFSaveOptions,
  WAFSettings,
} from './types'

/** 统计窗口：页面固定展示最近 24 小时。 */
const STATS_WINDOW_HOURS = 24

/**
 * WAF 防护页：页面持有唯一一份完整配置草稿，
 * 任何保存都提交整份对象，避免 PUT 全量替换丢掉并发修改。
 */
export function WAF() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState<WAFSettings | null>(null)
  const confirmedRef = useRef<WAFSettings | null>(null)

  const overviewQuery = useQuery({
    queryKey: WAF_OVERVIEW_QUERY_KEY,
    queryFn: getWafOverview,
    meta: { errorToast: false },
  })

  // overview 首次到达时初始化草稿；之后只由保存结果或用户操作更新，避免覆盖未保存的编辑。
  useEffect(() => {
    if (!overviewQuery.data || confirmedRef.current) return
    const settings = toWafSettings(overviewQuery.data)
    confirmedRef.current = settings
    setDraft(settings)
  }, [overviewQuery.data])

  const statsQuery = useQuery({
    queryKey: [...WAF_STATS_QUERY_KEY, STATS_WINDOW_HOURS],
    queryFn: () => getWafStats(STATS_WINDOW_HOURS),
    meta: { errorToast: false },
    enabled: Boolean(overviewQuery.data),
  })

  const saveMutation = useMutation({
    mutationFn: (variables: { settings: WAFSettings; optimistic: boolean }) =>
      updateWafSettings(toWafPayload(variables.settings)),
    meta: { errorToast: false },
    onSuccess: (overview: WAFOverview) => {
      const settings = toWafSettings(overview)
      confirmedRef.current = settings
      queryClient.setQueryData(WAF_OVERVIEW_QUERY_KEY, overview)
      setDraft(settings)
      void queryClient.invalidateQueries({ queryKey: WAF_STATS_QUERY_KEY })
      toast.success(t('WAF settings saved'))
    },
    onError: (error, variables) => {
      if (variables.optimistic) setDraft(confirmedRef.current)
      handleServerError(error, t('WAF settings could not be saved.'))
    },
  })

  const saving = saveMutation.isPending

  /** 提交整份配置；optimistic 为 true 时先更新界面，失败回滚。 */
  const save = async (settings: WAFSettings, options: WAFSaveOptions = {}) => {
    if (options.optimistic) setDraft(settings)
    try {
      await saveMutation.mutateAsync({
        settings,
        optimistic: Boolean(options.optimistic),
      })
      return true
    } catch {
      return false
    }
  }

  /** 仅修改草稿（文本、数字等显式保存的字段）。 */
  const patchDraft = (patch: Partial<WAFSettings>) => {
    setDraft((previous) => (previous ? { ...previous, ...patch } : previous))
  }

  /** 修改并立即保存（总开关、防护模式、规则开关）。 */
  const applyPatch = (patch: Partial<WAFSettings>) => {
    if (!draft) return
    void save({ ...draft, ...patch }, { optimistic: true })
  }

  const saveCustomRules = (
    rules: WAFCustomRule[],
    options?: WAFSaveOptions
  ): Promise<boolean> => {
    if (!draft) return Promise.resolve(false)
    return save({ ...draft, custom_rules: rules }, options)
  }

  const renderContent = () => {
    if (overviewQuery.isError) {
      return (
        <ErrorState
          title={t('WAF settings could not be loaded.')}
          description={overviewQuery.error.message}
          onRetry={() => void overviewQuery.refetch()}
        />
      )
    }
    const overview = overviewQuery.data
    const stats = statsQuery.data ?? overview?.stats
    if (!draft || !overview || !stats) {
      return <LoadingState />
    }
    const numbersValid = isWafNumbersValid(draft)
    return (
      <div className='space-y-4'>
        <WAFStatusCard
          draft={draft}
          stats={stats}
          recordsTotal={overview.storage.records_total}
          clientIp={overview.client_ip}
          saving={saving}
          onApply={applyPatch}
        />
        <WAFHumanCheckCard />
        <WAFRulesCard
          rules={draft.rules}
          saving={saving}
          onApply={applyPatch}
        />
        <WAFCcCard
          draft={draft}
          saving={saving}
          valid={numbersValid}
          onChange={patchDraft}
          onSave={() => {
            void save(draft)
          }}
        />
        <WAFAutoBanCard
          draft={draft}
          saving={saving}
          valid={numbersValid}
          onChange={patchDraft}
          onSave={() => {
            void save(draft)
          }}
        />
        <WAFCustomRulesCard
          rules={draft.custom_rules}
          saving={saving}
          onSaveRules={saveCustomRules}
        />
        <WAFAdvancedCard
          draft={draft}
          saving={saving}
          valid={numbersValid}
          onChange={patchDraft}
          onSave={() => {
            void save(draft)
          }}
        />
        <WAFRecordsCard
          customRules={draft.custom_rules}
          onCleared={() => {
            void queryClient.invalidateQueries({
              queryKey: WAF_STATS_QUERY_KEY,
            })
            void queryClient.invalidateQueries({
              queryKey: WAF_OVERVIEW_QUERY_KEY,
            })
          }}
        />
      </div>
    )
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        <span className='inline-flex min-w-0 items-center gap-2'>
          <span className='truncate'>{t('WAF Protection')}</span>
          <Badge variant='outline' className='shrink-0'>
            Root
          </Badge>
        </span>
      </SectionPageLayout.Title>
      <SectionPageLayout.Content>{renderContent()}</SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
