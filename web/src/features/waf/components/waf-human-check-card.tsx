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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { TitledCard } from '@/components/ui/titled-card'
import { handleServerError } from '@/lib/handle-server-error'

import {
  getWafHumanCheck,
  updateWafHumanCheck,
  WAF_HUMAN_CHECK_QUERY_KEY,
} from '../api'
import type { WAFHumanCheckOverview, WAFHumanCheckSettings } from '../types'
import { WAFHumanCheckForm } from './waf-human-check-form'
import { WAFHumanCheckStatsPanel } from './waf-human-check-stats'

/** 服务端配置转成本地草稿：只保留可编辑字段，统计不参与保存。 */
function toHumanCheckDraft(
  overview: WAFHumanCheckOverview
): WAFHumanCheckSettings {
  return {
    enabled: overview.enabled,
    mode: overview.mode,
    difficulty: overview.difficulty,
    challenge_ttl_seconds: overview.challenge_ttl_seconds,
    actions: { ...overview.actions },
  }
}

/** 人机校验卡片：开关/模式/难度/生效范围，以及最近 24 小时的统计。 */
export function WAFHumanCheckCard() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState<WAFHumanCheckSettings | null>(null)

  const query = useQuery({
    queryKey: WAF_HUMAN_CHECK_QUERY_KEY,
    queryFn: getWafHumanCheck,
    meta: { errorToast: false },
  })

  // 用户改过就用本地草稿，否则跟随服务端数据，避免重新拉取时丢掉未保存的编辑。
  const settings = draft ?? (query.data ? toHumanCheckDraft(query.data) : null)

  const saveMutation = useMutation({
    mutationFn: updateWafHumanCheck,
    meta: { errorToast: false },
    onSuccess: (overview: WAFHumanCheckOverview) => {
      queryClient.setQueryData(WAF_HUMAN_CHECK_QUERY_KEY, overview)
      setDraft(toHumanCheckDraft(overview))
      toast.success(t('Human check settings saved'))
    },
    onError: (error) => {
      handleServerError(error, t('Human check settings could not be saved.'))
    },
  })

  const saving = saveMutation.isPending
  const mode = settings?.mode ?? 'monitor'

  const patchDraft = (patch: Partial<WAFHumanCheckSettings>) => {
    if (!settings) return
    setDraft({ ...settings, ...patch })
  }

  const renderBody = () => {
    if (query.isError) {
      return (
        <ErrorState
          title={t('Human check could not be loaded.')}
          description={query.error.message}
          onRetry={() => void query.refetch()}
        />
      )
    }
    const overview = query.data
    if (!settings || !overview) return <LoadingState />

    return (
      <div className='space-y-5'>
        <WAFHumanCheckForm
          settings={settings}
          saving={saving}
          onChange={patchDraft}
          onSave={() => saveMutation.mutate(settings)}
        />
        <WAFHumanCheckStatsPanel stats={overview.stats} />
      </div>
    )
  }

  return (
    <TitledCard
      title={t('Human check')}
      description={t(
        'The browser must solve a short SHA-256 challenge before the request is accepted. Requests without it are counted as rejected.'
      )}
      disableHoverEffect
      action={
        <Badge variant={mode === 'block' ? 'warning' : 'secondary'}>
          {mode === 'block' ? t('Block') : t('Monitor only')}
        </Badge>
      }
    >
      {renderBody()}
    </TitledCard>
  )
}
