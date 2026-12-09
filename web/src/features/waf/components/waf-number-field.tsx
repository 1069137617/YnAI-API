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

import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import {
  isWafNumberInRange,
  WAF_NUMBER_RANGES,
  type WAFNumberKey,
} from '../lib/waf'

type WAFNumberFieldProps = {
  id: string
  label: string
  rangeKey: WAFNumberKey
  value: number
  disabled?: boolean
  /** 输入框下方的补充说明，用于解释该数值的业务含义。 */
  description?: string
  onChange: (value: number) => void
}

/**
 * 受控数字输入：空值存为 0（所有数值项下界都大于 0），
 * 越界时标红并提示区间，由卡片决定是否禁用保存。
 */
export function WAFNumberField(props: WAFNumberFieldProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const range = WAF_NUMBER_RANGES[props.rangeKey]
  const valid = isWafNumberInRange(props.rangeKey, props.value)
  const min = formatNumber(range.min, locale)
  const max = formatNumber(range.max, locale)

  return (
    <div className='space-y-1.5'>
      <Label htmlFor={props.id}>{props.label}</Label>
      <Input
        id={props.id}
        type='number'
        inputMode='numeric'
        step={1}
        min={range.min}
        max={range.max}
        value={
          Number.isFinite(props.value) && props.value !== 0 ? props.value : ''
        }
        aria-invalid={valid ? undefined : true}
        disabled={props.disabled}
        onChange={(event) =>
          props.onChange(
            event.target.value === '' ? 0 : Number(event.target.value)
          )
        }
      />
      {props.description ? (
        <p className='text-muted-foreground text-xs'>{props.description}</p>
      ) : null}
      {valid ? (
        <p className='text-muted-foreground text-xs'>
          {t('Between {{min}} and {{max}}.', { min, max })}
        </p>
      ) : (
        <p role='alert' className='text-destructive text-xs'>
          {t('Enter a whole number between {{min}} and {{max}}.', {
            min,
            max,
          })}
        </p>
      )}
    </div>
  )
}
