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

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { TitledCard } from '@/components/ui/titled-card'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import { countEnabledRules } from '../lib/waf'
import type { WAFMode, WAFSettings, WAFStats } from '../types'

type WAFStatusCardProps = {
  draft: WAFSettings
  stats: WAFStats
  recordsTotal: number
  clientIp: string
  saving: boolean
  onApply: (patch: Partial<WAFSettings>) => void
}

/** 一个统计数字。 */
function WAFStat(props: { label: string; value: string }) {
  return (
    <div className='rounded-lg border px-3 py-2'>
      <dt className='text-muted-foreground text-xs'>{props.label}</dt>
      <dd className='mt-1 text-xl font-semibold tabular-nums'>{props.value}</dd>
    </div>
  )
}

/** 总开关卡片：开关、防护模式、当前识别 IP 与 24h 统计。 */
export function WAFStatusCard(props: WAFStatusCardProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const enabled = props.draft.enabled
  const mode = props.draft.mode
  const hours = props.stats.window_hours

  let statusText = t(
    'WAF is off. Every request passes through without inspection.'
  )
  if (enabled) {
    statusText =
      mode === 'monitor'
        ? t(
            'Matching requests are recorded but not blocked. Review false positives before switching to block.'
          )
        : t('Matching requests are blocked with 403; CC limits answer 429.')
  }

  const changeMode = (next: WAFMode) => {
    if (next === mode) return
    props.onApply({ mode: next })
  }

  return (
    <TitledCard
      title={t('WAF Protection')}
      description={statusText}
      disableHoverEffect
      action={
        <div className='flex items-center justify-end gap-2'>
          <Badge variant={enabled ? 'default' : 'secondary'}>
            {enabled ? t('Enabled') : t('Disabled')}
          </Badge>
          <Switch
            aria-label={t('Enable WAF Protection')}
            checked={enabled}
            disabled={props.saving}
            onCheckedChange={(checked) => props.onApply({ enabled: checked })}
          />
        </div>
      }
    >
      <div className='space-y-4'>
        <div className='flex flex-wrap items-center gap-2'>
          <span className='text-sm font-medium'>{t('Protection mode')}</span>
          <div
            role='group'
            aria-label={t('Protection mode')}
            className='flex flex-wrap gap-2'
          >
            <Button
              type='button'
              size='sm'
              variant={mode === 'block' ? 'default' : 'outline'}
              aria-pressed={mode === 'block'}
              disabled={props.saving}
              onClick={() => changeMode('block')}
            >
              {t('Block')}
            </Button>
            <Button
              type='button'
              size='sm'
              variant={mode === 'monitor' ? 'default' : 'outline'}
              aria-pressed={mode === 'monitor'}
              disabled={props.saving}
              onClick={() => changeMode('monitor')}
            >
              {t('Monitor only')}
            </Button>
          </div>
        </div>

        <div className='space-y-1'>
          <div className='flex flex-wrap items-baseline gap-x-2 gap-y-1'>
            <span className='text-sm font-medium'>
              {t('Client IP seen by the server')}
            </span>
            <code className='bg-muted rounded px-1.5 py-0.5 font-mono text-xs'>
              {props.clientIp || '-'}
            </code>
          </div>
          <p className='text-muted-foreground text-xs'>
            {t('Used to check the real client IP the gateway resolves.')}
          </p>
        </div>

        <dl className='grid gap-3 sm:grid-cols-2 lg:grid-cols-4'>
          <WAFStat
            label={t('Blocked ({{hours}}h)', { hours })}
            value={formatNumber(props.stats.blocked, locale)}
          />
          <WAFStat
            label={t('Monitored ({{hours}}h)', { hours })}
            value={formatNumber(props.stats.monitored, locale)}
          />
          <WAFStat
            label={t('Enabled rules')}
            value={formatNumber(countEnabledRules(props.draft.rules), locale)}
          />
          <WAFStat
            label={t('Stored records')}
            value={formatNumber(props.recordsTotal, locale)}
          />
        </dl>
      </div>
    </TitledCard>
  )
}
