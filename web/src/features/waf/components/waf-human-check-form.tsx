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
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'

import type { WAFHumanCheckAction, WAFHumanCheckSettings } from '../types'

/** 生效范围的可选项，顺序即界面顺序。 */
const HUMAN_CHECK_ACTIONS: readonly {
  value: WAFHumanCheckAction
  label: string
}[] = [
  { value: 'login', label: 'Login' },
  { value: 'register', label: 'Sign up' },
  { value: 'send_email', label: 'Verification email' },
  { value: 'reset_password', label: 'Password reset' },
]

/** 难度可选值；前导零位数越多，浏览器求解越慢。 */
const HUMAN_CHECK_DIFFICULTIES = [2, 3, 4, 5, 6] as const

type WAFHumanCheckFormProps = {
  settings: WAFHumanCheckSettings
  saving: boolean
  onChange: (patch: Partial<WAFHumanCheckSettings>) => void
  onSave: () => void
}

/** 人机校验配置表单：本地草稿由卡片持有，这里只负责渲染与回传改动。 */
export function WAFHumanCheckForm(props: WAFHumanCheckFormProps) {
  const { t } = useTranslation()
  const settings = props.settings

  return (
    <div className='space-y-5'>
      <div className='flex flex-wrap items-center justify-between gap-3'>
        <Label htmlFor='waf-human-check-enabled'>
          {t('Enable human check')}
        </Label>
        <Switch
          id='waf-human-check-enabled'
          checked={settings.enabled}
          disabled={props.saving}
          onCheckedChange={(checked) => props.onChange({ enabled: checked })}
        />
      </div>

      <div className='grid gap-4 sm:grid-cols-2'>
        <div className='space-y-1.5'>
          <Label htmlFor='waf-human-check-mode'>{t('Protection mode')}</Label>
          <Select
            value={settings.mode}
            onValueChange={(value) => {
              if (value === 'monitor' || value === 'block') {
                props.onChange({ mode: value })
              }
            }}
          >
            <SelectTrigger id='waf-human-check-mode' className='w-full'>
              <SelectValue>
                {settings.mode === 'monitor' ? t('Monitor only') : t('Block')}
              </SelectValue>
            </SelectTrigger>
            <SelectContent alignItemWithTrigger={false}>
              <SelectGroup>
                <SelectItem value='monitor'>{t('Monitor only')}</SelectItem>
                <SelectItem value='block'>{t('Block')}</SelectItem>
              </SelectGroup>
            </SelectContent>
          </Select>
        </div>

        <div className='space-y-1.5'>
          <Label htmlFor='waf-human-check-difficulty'>
            {t('Challenge difficulty')}
          </Label>
          <Select
            value={String(settings.difficulty)}
            onValueChange={(value) => {
              const difficulty = Number(value)
              if (Number.isInteger(difficulty)) props.onChange({ difficulty })
            }}
          >
            <SelectTrigger id='waf-human-check-difficulty' className='w-full'>
              <SelectValue>{settings.difficulty}</SelectValue>
            </SelectTrigger>
            <SelectContent alignItemWithTrigger={false}>
              <SelectGroup>
                {HUMAN_CHECK_DIFFICULTIES.map((level) => (
                  <SelectItem key={level} value={String(level)}>
                    {level}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
          <p className='text-muted-foreground text-xs'>
            {t(
              'Leading zero hex characters; each level roughly quadruples the solve time.'
            )}
          </p>
        </div>
      </div>

      <fieldset className='space-y-2'>
        <legend className='text-sm font-medium'>{t('Applies to')}</legend>
        <div className='grid gap-2 sm:grid-cols-2'>
          {HUMAN_CHECK_ACTIONS.map((action) => {
            const id = `waf-human-check-action-${action.value}`
            return (
              <div key={action.value} className='flex items-center gap-2'>
                <Checkbox
                  id={id}
                  checked={settings.actions[action.value]}
                  disabled={props.saving}
                  onCheckedChange={(checked) =>
                    props.onChange({
                      actions: {
                        ...settings.actions,
                        [action.value]: checked === true,
                      },
                    })
                  }
                />
                <Label htmlFor={id} className='font-normal'>
                  {t(action.label)}
                </Label>
              </div>
            )
          })}
        </div>
      </fieldset>

      <div className='flex flex-wrap items-center justify-end gap-3'>
        <Button type='button' onClick={props.onSave} disabled={props.saving}>
          {props.saving ? t('Saving...') : t('Save')}
        </Button>
      </div>
    </div>
  )
}
