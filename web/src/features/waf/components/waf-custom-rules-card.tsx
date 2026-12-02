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
import { Pencil, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { StaticDataTable } from '@/components/data-table'
import { EmptyState } from '@/components/empty-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import {
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { TitledCard } from '@/components/ui/titled-card'

import { describeCustomRule } from '../lib/waf'
import type { WAFCustomRule, WAFSaveOptions } from '../types'
import { WAFCustomRuleDialog } from './waf-custom-rule-dialog'

type WAFCustomRulesCardProps = {
  rules: WAFCustomRule[]
  saving: boolean
  onSaveRules: (
    rules: WAFCustomRule[],
    options?: WAFSaveOptions
  ) => Promise<boolean>
}

/** 自定义规则卡片：表格 + 新增/编辑对话框 + 删除确认。 */
export function WAFCustomRulesCard(props: WAFCustomRulesCardProps) {
  const { t } = useTranslation()
  const [editor, setEditor] = useState<WAFCustomRule | 'new' | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<WAFCustomRule | null>(null)

  const submitRule = (rule: WAFCustomRule) => {
    const exists = props.rules.some(
      (item) => item.id !== '' && item.id === rule.id
    )
    const next = exists
      ? props.rules.map((item) => (item.id === rule.id ? rule : item))
      : [...props.rules, rule]
    return props.onSaveRules(next)
  }

  const toggleRule = (rule: WAFCustomRule, enabled: boolean) => {
    void props.onSaveRules(
      props.rules.map((item) =>
        item.id === rule.id ? { ...item, enabled } : item
      ),
      { optimistic: true }
    )
  }

  const confirmDelete = async () => {
    if (!deleteTarget) return
    const target = deleteTarget
    const saved = await props.onSaveRules(
      props.rules.filter((item) => item.id !== target.id),
      { optimistic: true }
    )
    if (saved) setDeleteTarget(null)
  }

  return (
    <TitledCard
      title={t('Custom rules')}
      description={t(
        'Rules that inspect the path, query, headers, body or client IP and block or monitor the request.'
      )}
      disableHoverEffect
      action={
        <Button
          type='button'
          size='sm'
          disabled={props.saving}
          onClick={() => setEditor('new')}
        >
          <Plus />
          {t('New rule')}
        </Button>
      }
    >
      {props.rules.length === 0 ? (
        <EmptyState
          title={t('No custom rules yet.')}
          description={t(
            'Add a rule to cover requests the built-in rules do not catch.'
          )}
          className='min-h-32'
          bordered
        />
      ) : (
        <StaticDataTable tableClassName='min-w-[860px]'>
          <TableHeader>
            <TableRow className='bg-muted/40 hover:bg-muted/40'>
              <TableHead className='h-9 w-[200px] px-4 text-xs'>
                {t('Name')}
              </TableHead>
              <TableHead className='h-9 min-w-[320px] text-xs'>
                {t('Conditions')}
              </TableHead>
              <TableHead className='h-9 w-[110px] text-xs'>
                {t('Action')}
              </TableHead>
              <TableHead className='h-9 w-[90px] text-xs'>
                {t('Enabled')}
              </TableHead>
              <TableHead className='h-9 w-[100px] pr-4 text-right text-xs'>
                {t('Actions')}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {props.rules.map((rule) => (
              <TableRow key={rule.id || rule.name}>
                <TableCell className='px-4 py-3 align-middle'>
                  <div className='space-y-0.5'>
                    <div className='font-medium'>{rule.name}</div>
                    <div className='text-muted-foreground font-mono text-[11px]'>
                      {rule.id || '-'}
                    </div>
                  </div>
                </TableCell>
                <TableCell className='max-w-[420px] py-3 align-middle'>
                  <span
                    className='text-muted-foreground block truncate font-mono text-[11px]'
                    title={describeCustomRule(rule, t('All methods'))}
                  >
                    {describeCustomRule(rule, t('All methods'))}
                  </span>
                </TableCell>
                <TableCell className='py-3 align-middle'>
                  <Badge
                    variant={
                      rule.action === 'block' ? 'destructive' : 'warning'
                    }
                  >
                    {rule.action === 'block' ? t('Block') : t('Monitor only')}
                  </Badge>
                </TableCell>
                <TableCell className='py-3 align-middle'>
                  <Switch
                    aria-label={t('Enable {{rule}}', { rule: rule.name })}
                    checked={rule.enabled}
                    disabled={props.saving}
                    onCheckedChange={(checked) => toggleRule(rule, checked)}
                  />
                </TableCell>
                <TableCell className='py-3 pr-4 align-middle'>
                  <div className='flex justify-end gap-1'>
                    <Button
                      type='button'
                      variant='ghost'
                      size='icon-sm'
                      aria-label={t('Edit {{rule}}', { rule: rule.name })}
                      disabled={props.saving}
                      onClick={() => setEditor(rule)}
                    >
                      <Pencil />
                    </Button>
                    <Button
                      type='button'
                      variant='ghost'
                      size='icon-sm'
                      aria-label={t('Delete {{rule}}', { rule: rule.name })}
                      disabled={props.saving}
                      onClick={() => setDeleteTarget(rule)}
                    >
                      <Trash2 />
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </StaticDataTable>
      )}

      {editor != null ? (
        <WAFCustomRuleDialog
          key={editor === 'new' ? 'new' : editor.id}
          rule={editor === 'new' ? null : editor}
          saving={props.saving}
          onOpenChange={(open) => {
            if (!open) setEditor(null)
          }}
          onSubmit={submitRule}
        />
      ) : null}

      <ConfirmDialog
        open={deleteTarget != null}
        onOpenChange={(open) => {
          if (!open && !props.saving) setDeleteTarget(null)
        }}
        title={t('Delete custom rule')}
        desc={t('Delete the rule "{{name}}"? This cannot be undone.', {
          name: deleteTarget?.name ?? '',
        })}
        destructive
        isLoading={props.saving}
        confirmText={props.saving ? t('Deleting...') : t('Delete')}
        handleConfirm={() => {
          void confirmDelete()
        }}
      />
    </TitledCard>
  )
}
