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
import { Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'

import {
  createEmptyCondition,
  WAF_CONDITION_FIELDS,
  WAF_CONDITION_OPERATORS,
  WAF_MAX_CONDITIONS,
} from '../lib/waf'
import type {
  WAFCondition,
  WAFConditionField,
  WAFConditionOperator,
} from '../types'

type WAFRuleConditionEditorProps = {
  conditions: WAFCondition[]
  disabled: boolean
  onChange: (conditions: WAFCondition[]) => void
}

/** 自定义规则的条件行编辑器：1~3 行，字段/比较方式/值。 */
export function WAFRuleConditionEditor(props: WAFRuleConditionEditorProps) {
  const { t } = useTranslation()

  const updateCondition = (index: number, condition: WAFCondition) => {
    props.onChange(
      props.conditions.map((item, itemIndex) =>
        itemIndex === index ? condition : item
      )
    )
  }

  const removeCondition = (index: number) => {
    props.onChange(
      props.conditions.filter((_, itemIndex) => itemIndex !== index)
    )
  }

  const addCondition = () => {
    props.onChange([...props.conditions, createEmptyCondition()])
  }

  return (
    <div className='space-y-2'>
      {props.conditions.map((condition, index) => {
        const position = index + 1
        const fieldLabel = t('Condition {{index}} field', { index: position })
        const operatorLabel = t('Condition {{index}} operator', {
          index: position,
        })
        const valueLabel = t('Condition {{index}} value', { index: position })
        const headerLabel = t('Condition {{index}} header name', {
          index: position,
        })
        return (
          // 条件行是位置化输入，没有稳定 ID；用下标保持输入焦点不跳。
          // oxlint-disable-next-line react/no-array-index-key
          <div key={index} className='space-y-2 rounded-lg border p-2'>
            <div className='grid gap-2 sm:grid-cols-[8rem_9rem_minmax(0,1fr)_auto] sm:items-end'>
              <div className='space-y-1'>
                <Label
                  htmlFor={`waf-condition-field-${index}`}
                  className='text-xs'
                >
                  {fieldLabel}
                </Label>
                <NativeSelect
                  id={`waf-condition-field-${index}`}
                  aria-label={fieldLabel}
                  className='w-full'
                  value={condition.field}
                  disabled={props.disabled}
                  onChange={(event) =>
                    updateCondition(index, {
                      ...condition,
                      field: event.target.value as WAFConditionField,
                    })
                  }
                >
                  {WAF_CONDITION_FIELDS.map((field) => (
                    <NativeSelectOption key={field} value={field}>
                      {field}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              </div>
              <div className='space-y-1'>
                <Label
                  htmlFor={`waf-condition-operator-${index}`}
                  className='text-xs'
                >
                  {operatorLabel}
                </Label>
                <NativeSelect
                  id={`waf-condition-operator-${index}`}
                  aria-label={operatorLabel}
                  className='w-full'
                  value={condition.operator}
                  disabled={props.disabled}
                  onChange={(event) =>
                    updateCondition(index, {
                      ...condition,
                      operator: event.target.value as WAFConditionOperator,
                    })
                  }
                >
                  {WAF_CONDITION_OPERATORS.map((operator) => (
                    <NativeSelectOption key={operator} value={operator}>
                      {operator}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              </div>
              <div className='space-y-1'>
                <Label
                  htmlFor={`waf-condition-value-${index}`}
                  className='text-xs'
                >
                  {valueLabel}
                </Label>
                <Input
                  id={`waf-condition-value-${index}`}
                  aria-label={valueLabel}
                  value={condition.value}
                  disabled={props.disabled}
                  onChange={(event) =>
                    updateCondition(index, {
                      ...condition,
                      value: event.target.value,
                    })
                  }
                />
              </div>
              <Button
                type='button'
                variant='ghost'
                size='icon'
                aria-label={t('Remove condition')}
                disabled={props.disabled || props.conditions.length <= 1}
                onClick={() => removeCondition(index)}
              >
                <Trash2 />
              </Button>
            </div>
            {condition.field === 'header' ? (
              <div className='space-y-1'>
                <Label
                  htmlFor={`waf-condition-header-${index}`}
                  className='text-xs'
                >
                  {headerLabel}
                </Label>
                <Input
                  id={`waf-condition-header-${index}`}
                  aria-label={headerLabel}
                  value={condition.header_name ?? ''}
                  placeholder='x-api-key'
                  disabled={props.disabled}
                  onChange={(event) =>
                    updateCondition(index, {
                      ...condition,
                      header_name: event.target.value,
                    })
                  }
                />
              </div>
            ) : null}
          </div>
        )
      })}
      <Button
        type='button'
        variant='outline'
        size='sm'
        disabled={
          props.disabled || props.conditions.length >= WAF_MAX_CONDITIONS
        }
        onClick={addCondition}
      >
        <Plus />
        {t('Add condition')}
      </Button>
    </div>
  )
}
