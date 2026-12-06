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

import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { TitledCard } from '@/components/ui/titled-card'

import { joinWafLines, splitWafLines } from '../lib/waf'
import type { WAFSettings } from '../types'
import { WAFNumberField } from './waf-number-field'

type WAFLinesFieldProps = {
  id: string
  label: string
  hint: string
  value: string
  disabled: boolean
  onChange: (text: string) => void
}

/** 多行文本输入：一行一个条目，保存时再去空白与空行。 */
function WAFLinesField(props: WAFLinesFieldProps) {
  return (
    <div className='space-y-1.5'>
      <Label htmlFor={props.id}>{props.label}</Label>
      <Textarea
        id={props.id}
        rows={4}
        value={props.value}
        disabled={props.disabled}
        onChange={(event) => props.onChange(event.target.value)}
      />
      <p className='text-muted-foreground text-xs'>{props.hint}</p>
    </div>
  )
}

type WAFAdvancedCardProps = {
  draft: WAFSettings
  saving: boolean
  valid: boolean
  onChange: (patch: Partial<WAFSettings>) => void
  onSave: () => void
}

/** 高级设置：IP 名单、排除路径、正文检测与记录保留策略。 */
export function WAFAdvancedCard(props: WAFAdvancedCardProps) {
  const { t } = useTranslation()

  return (
    <TitledCard
      title={t('Advanced settings')}
      description={t(
        'Lists use one entry per line. Paths are matched as prefixes. Changes here are saved with the button below.'
      )}
      disableHoverEffect
    >
      <div className='space-y-4'>
        <div className='grid gap-4 sm:grid-cols-2'>
          <WAFLinesField
            id='waf-ip-blacklist'
            label={t('IP blacklist')}
            hint={t(
              'One IP or CIDR per line. Hits are blocked by the IP Blacklist rule.'
            )}
            value={joinWafLines(props.draft.ip_blacklist)}
            disabled={props.saving}
            onChange={(text) =>
              props.onChange({ ip_blacklist: splitWafLines(text) })
            }
          />
          <WAFLinesField
            id='waf-ip-whitelist'
            label={t('IP whitelist')}
            hint={t('One IP or CIDR per line. These clients skip every rule.')}
            value={joinWafLines(props.draft.ip_whitelist)}
            disabled={props.saving}
            onChange={(text) =>
              props.onChange({ ip_whitelist: splitWafLines(text) })
            }
          />
          <WAFLinesField
            id='waf-exclude-paths'
            label={t('Excluded paths')}
            hint={t('One path prefix per line. All rules skip these paths.')}
            value={joinWafLines(props.draft.exclude_paths)}
            disabled={props.saving}
            onChange={(text) =>
              props.onChange({ exclude_paths: splitWafLines(text) })
            }
          />
          <WAFLinesField
            id='waf-body-exclude-paths'
            label={t('Body inspection excluded paths')}
            hint={t(
              'One path prefix per line. Only request body inspection is skipped.'
            )}
            value={joinWafLines(props.draft.body_exclude_paths)}
            disabled={props.saving}
            onChange={(text) =>
              props.onChange({ body_exclude_paths: splitWafLines(text) })
            }
          />
        </div>

        <div className='grid gap-4 sm:grid-cols-2'>
          <div className='space-y-1.5'>
            <div className='flex items-center justify-between gap-3'>
              <Label htmlFor='waf-inspect-body'>
                {t('Inspect request body')}
              </Label>
              <Switch
                id='waf-inspect-body'
                checked={props.draft.inspect_body}
                disabled={props.saving}
                onCheckedChange={(checked) =>
                  props.onChange({ inspect_body: checked })
                }
              />
            </div>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Only the leading part of control-plane requests is inspected.'
              )}
            </p>
          </div>
          <WAFNumberField
            id='waf-body-limit-kb'
            label={t('Body inspection limit (KB)')}
            rangeKey='body_limit_kb'
            value={props.draft.body_limit_kb}
            disabled={props.saving || !props.draft.inspect_body}
            onChange={(value) => props.onChange({ body_limit_kb: value })}
          />
          <WAFNumberField
            id='waf-retention-days'
            label={t('Record retention (days)')}
            rangeKey='retention_days'
            value={props.draft.retention_days}
            disabled={props.saving}
            onChange={(value) => props.onChange({ retention_days: value })}
          />
          <WAFNumberField
            id='waf-max-records'
            label={t('Maximum stored records')}
            rangeKey='max_records'
            value={props.draft.max_records}
            disabled={props.saving}
            onChange={(value) => props.onChange({ max_records: value })}
          />
        </div>

        <div className='grid gap-4 sm:grid-cols-2'>
          <div className='space-y-1.5'>
            <div className='flex items-center justify-between gap-3'>
              <Label htmlFor='waf-capture-body'>
                {t('Capture blocked request bodies')}
              </Label>
              <Switch
                id='waf-capture-body'
                checked={props.draft.capture_body.enabled}
                disabled={props.saving}
                onCheckedChange={(checked) =>
                  props.onChange({
                    capture_body: {
                      ...props.draft.capture_body,
                      enabled: checked,
                    },
                  })
                }
              />
            </div>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Bodies of blocked control-plane requests are saved to files on the server. Relay (/v1) bodies are never captured.'
              )}
            </p>
          </div>
          <WAFNumberField
            id='waf-capture-max-kb'
            label={t('Captured body limit (KB)')}
            rangeKey='capture_body.max_kb'
            value={props.draft.capture_body.max_kb}
            disabled={props.saving || !props.draft.capture_body.enabled}
            onChange={(value) =>
              props.onChange({
                capture_body: { ...props.draft.capture_body, max_kb: value },
              })
            }
          />
          <WAFNumberField
            id='waf-capture-max-total-mb'
            label={t('Captured body storage limit (MB)')}
            rangeKey='capture_body.max_total_mb'
            value={props.draft.capture_body.max_total_mb}
            disabled={props.saving || !props.draft.capture_body.enabled}
            onChange={(value) =>
              props.onChange({
                capture_body: {
                  ...props.draft.capture_body,
                  max_total_mb: value,
                },
              })
            }
          />
          <WAFNumberField
            id='waf-capture-retention-days'
            label={t('Captured body retention (days)')}
            rangeKey='capture_body.retention_days'
            value={props.draft.capture_body.retention_days}
            disabled={props.saving || !props.draft.capture_body.enabled}
            onChange={(value) =>
              props.onChange({
                capture_body: {
                  ...props.draft.capture_body,
                  retention_days: value,
                },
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
