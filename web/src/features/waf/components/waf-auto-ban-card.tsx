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
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { TitledCard } from '@/components/ui/titled-card'

import type { WAFSettings } from '../types'
import { WAFBansTable } from './waf-bans-table'
import { WAFNumberField } from './waf-number-field'

type WAFAutoBanCardProps = {
  draft: WAFSettings
  saving: boolean
  valid: boolean
  onChange: (patch: Partial<WAFSettings>) => void
  onSave: () => void
}

/** 自动封禁卡片：命中阈值配置 + 当前封禁名单。 */
export function WAFAutoBanCard(props: WAFAutoBanCardProps) {
  const { t } = useTranslation()
  const autoBan = props.draft.auto_ban

  const patchAutoBan = (patch: Partial<WAFSettings['auto_ban']>) => {
    props.onChange({ auto_ban: { ...autoBan, ...patch } })
  }

  return (
    <TitledCard
      title={t('Auto ban')}
      description={t(
        'An IP is banned for a while once it hits the rules often enough. Ban state lives in memory and is cleared when the process restarts.'
      )}
      disableHoverEffect
      action={
        <Badge variant={autoBan.enabled ? 'default' : 'secondary'}>
          {autoBan.enabled ? t('Enabled') : t('Disabled')}
        </Badge>
      }
    >
      <div className='space-y-5'>
        <div className='space-y-4'>
          <div className='flex items-start justify-between gap-4'>
            <div className='space-y-1'>
              <Label htmlFor='waf-auto-ban-enabled'>
                {t('Enable auto ban')}
              </Label>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Only rule hits count towards the threshold; CC rate limits are ignored.'
                )}
              </p>
            </div>
            <Switch
              id='waf-auto-ban-enabled'
              checked={autoBan.enabled}
              disabled={props.saving}
              onCheckedChange={(checked) => patchAutoBan({ enabled: checked })}
            />
          </div>

          <div className='grid gap-4 sm:grid-cols-2'>
            <WAFNumberField
              id='waf-auto-ban-threshold'
              label={t('Hits before ban')}
              rangeKey='auto_ban.threshold'
              value={autoBan.threshold}
              disabled={props.saving}
              onChange={(threshold) => patchAutoBan({ threshold })}
            />
            <WAFNumberField
              id='waf-auto-ban-window'
              label={t('Counting window (seconds)')}
              rangeKey='auto_ban.window_seconds'
              value={autoBan.window_seconds}
              disabled={props.saving}
              onChange={(windowSeconds) =>
                patchAutoBan({ window_seconds: windowSeconds })
              }
            />
            <WAFNumberField
              id='waf-auto-ban-duration'
              label={t('Ban duration (seconds)')}
              rangeKey='auto_ban.duration_seconds'
              value={autoBan.duration_seconds}
              disabled={props.saving}
              onChange={(durationSeconds) =>
                patchAutoBan({ duration_seconds: durationSeconds })
              }
            />
            <WAFNumberField
              id='waf-auto-ban-cc-duration'
              label={t('CC ban duration')}
              description={t(
                'Bans triggered by rate or concurrency limits use this duration; other rules use the ban duration above.'
              )}
              rangeKey='auto_ban.cc_duration_seconds'
              value={autoBan.cc_duration_seconds}
              disabled={props.saving}
              onChange={(ccDurationSeconds) =>
                patchAutoBan({ cc_duration_seconds: ccDurationSeconds })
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

        <WAFBansTable />
      </div>
    </TitledCard>
  )
}
