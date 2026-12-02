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
import { TitledCard } from '@/components/ui/titled-card'

import type { WAFSettings } from '../types'
import { WAFNumberField } from './waf-number-field'

type WAFCcCardProps = {
  draft: WAFSettings
  saving: boolean
  valid: boolean
  onChange: (patch: Partial<WAFSettings>) => void
  onSave: () => void
}

/** CC 防护卡片：速率与并发阈值，开关沿用内置规则里的权威开关。 */
export function WAFCcCard(props: WAFCcCardProps) {
  const { t } = useTranslation()

  return (
    <TitledCard
      title={t('CC protection')}
      description={t(
        'Limits per client IP. The on/off switches are the CC rules in the built-in rules card above.'
      )}
      disableHoverEffect
      action={
        <div className='flex flex-wrap justify-end gap-2'>
          <Badge
            variant={props.draft.rules.rate_limit ? 'default' : 'secondary'}
          >
            {t('Rate limit')}
            {props.draft.rules.rate_limit ? '' : ` · ${t('Off')}`}
          </Badge>
          <Badge
            variant={
              props.draft.rules.concurrency_limit ? 'default' : 'secondary'
            }
          >
            {t('Concurrency limit')}
            {props.draft.rules.concurrency_limit ? '' : ` · ${t('Off')}`}
          </Badge>
        </div>
      }
    >
      <div className='space-y-4'>
        <div className='grid gap-4 sm:grid-cols-2'>
          <WAFNumberField
            id='waf-rate-limit-count'
            label={t('Requests per window')}
            rangeKey='rate_limit.count'
            value={props.draft.rate_limit.count}
            disabled={props.saving}
            onChange={(count) =>
              props.onChange({
                rate_limit: { ...props.draft.rate_limit, count },
              })
            }
          />
          <WAFNumberField
            id='waf-rate-limit-window'
            label={t('Window (seconds)')}
            rangeKey='rate_limit.window_seconds'
            value={props.draft.rate_limit.window_seconds}
            disabled={props.saving}
            onChange={(windowSeconds) =>
              props.onChange({
                rate_limit: {
                  ...props.draft.rate_limit,
                  window_seconds: windowSeconds,
                },
              })
            }
          />
          <WAFNumberField
            id='waf-concurrency-limit-count'
            label={t('Concurrent requests per IP')}
            rangeKey='concurrency_limit.count'
            value={props.draft.concurrency_limit.count}
            disabled={props.saving}
            onChange={(count) =>
              props.onChange({
                concurrency_limit: { ...props.draft.concurrency_limit, count },
              })
            }
          />
        </div>
        <div className='flex flex-wrap items-center justify-end gap-3'>
          {props.valid ? null : (
            <p role='alert' className='text-destructive text-xs'>
              {t('Fix the highlighted numbers before saving.')}
            </p>
          )}
          <Button
            type='button'
            onClick={props.onSave}
            disabled={props.saving || !props.valid}
          >
            {props.saving ? t('Saving...') : t('Save')}
          </Button>
        </div>
      </div>
    </TitledCard>
  )
}
