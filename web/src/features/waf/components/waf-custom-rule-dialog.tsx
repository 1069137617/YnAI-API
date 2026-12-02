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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { FieldTitle } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'

import {
  createEmptyCustomRule,
  isValidRegex,
  normalizeCustomRule,
  parseWafMethods,
} from '../lib/waf'
import type { WAFCondition, WAFCustomRule, WAFMatch } from '../types'
import { WAFRuleConditionEditor } from './waf-rule-condition-editor'

type WAFCustomRuleDialogProps = {
  /** 传入规则表示编辑，传入 null 表示新增。 */
  rule: WAFCustomRule | null
  saving: boolean
  onOpenChange: (open: boolean) => void
  onSubmit: (rule: WAFCustomRule) => Promise<boolean>
}

/** 新增 / 编辑自定义规则的对话框。 */
export function WAFCustomRuleDialog(props: WAFCustomRuleDialogProps) {
  const { t } = useTranslation()
  const [rule, setRule] = useState<WAFCustomRule>(
    () => props.rule ?? createEmptyCustomRule()
  )
  const [methodsText, setMethodsText] = useState(() =>
    (props.rule?.methods ?? ['POST']).join(', ')
  )
  const [error, setError] = useState('')

  const submit = async () => {
    const candidate = normalizeCustomRule({
      ...rule,
      methods: parseWafMethods(methodsText),
    })
    if (!candidate.name) {
      setError(t('Enter a rule name.'))
      return
    }
    if (candidate.conditions.length === 0) {
      setError(t('Add at least one condition.'))
      return
    }
    if (candidate.conditions.some((condition) => !condition.value)) {
      setError(t('Every condition needs a value.'))
      return
    }
    if (
      candidate.conditions.some(
        (condition) => condition.field === 'header' && !condition.header_name
      )
    ) {
      setError(t('Enter the header name for a header condition.'))
      return
    }
    if (
      candidate.conditions.some(
        (condition) =>
          condition.operator === 'regex' && !isValidRegex(condition.value)
      )
    ) {
      setError(t('The regular expression is not valid.'))
      return
    }
    setError('')
    const saved = await props.onSubmit(candidate)
    if (saved) props.onOpenChange(false)
  }

  const changeConditions = (conditions: WAFCondition[]) => {
    setRule((previous) => ({ ...previous, conditions }))
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!props.saving) props.onOpenChange(open)
      }}
      title={props.rule ? t('Edit custom rule') : t('New custom rule')}
      description={t(
        'A rule matches requests by up to three conditions and applies the action you pick.'
      )}
      footer={
        <>
          <Button
            type='button'
            variant='outline'
            disabled={props.saving}
            onClick={() => props.onOpenChange(false)}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='button'
            disabled={props.saving}
            onClick={() => {
              void submit()
            }}
          >
            {props.saving ? t('Saving...') : t('Save')}
          </Button>
        </>
      }
    >
      <div className='space-y-4'>
        <div className='space-y-1.5'>
          <Label htmlFor='waf-custom-rule-name'>{t('Rule name')}</Label>
          <Input
            id='waf-custom-rule-name'
            value={rule.name}
            disabled={props.saving}
            onChange={(event) =>
              setRule((previous) => ({ ...previous, name: event.target.value }))
            }
          />
        </div>

        <div className='grid gap-3 sm:grid-cols-3'>
          <div className='space-y-1.5'>
            <Label htmlFor='waf-custom-rule-action'>{t('Action')}</Label>
            <NativeSelect
              id='waf-custom-rule-action'
              className='w-full'
              value={rule.action}
              disabled={props.saving}
              onChange={(event) =>
                setRule((previous) => ({
                  ...previous,
                  action:
                    event.target.value === 'monitor' ? 'monitor' : 'block',
                }))
              }
            >
              <NativeSelectOption value='block'>
                {t('Block')}
              </NativeSelectOption>
              <NativeSelectOption value='monitor'>
                {t('Monitor only')}
              </NativeSelectOption>
            </NativeSelect>
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='waf-custom-rule-match'>{t('Match')}</Label>
            <NativeSelect
              id='waf-custom-rule-match'
              className='w-full'
              value={rule.match}
              disabled={props.saving}
              onChange={(event) =>
                setRule((previous) => ({
                  ...previous,
                  match: event.target.value as WAFMatch,
                }))
              }
            >
              <NativeSelectOption value='all'>
                {t('Match all conditions')}
              </NativeSelectOption>
              <NativeSelectOption value='any'>
                {t('Match any condition')}
              </NativeSelectOption>
            </NativeSelect>
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='waf-custom-rule-methods'>{t('Methods')}</Label>
            <Input
              id='waf-custom-rule-methods'
              value={methodsText}
              placeholder='POST, GET'
              disabled={props.saving}
              onChange={(event) => setMethodsText(event.target.value)}
            />
            <p className='text-muted-foreground text-xs'>
              {t('Comma separated. Leave empty to match every method.')}
            </p>
          </div>
        </div>

        <div className='space-y-1.5'>
          <FieldTitle>{t('Conditions')}</FieldTitle>
          <WAFRuleConditionEditor
            conditions={rule.conditions}
            disabled={props.saving}
            onChange={changeConditions}
          />
        </div>

        {error ? (
          <p role='alert' className='text-destructive text-xs'>
            {error}
          </p>
        ) : null}
      </div>
    </Dialog>
  )
}
