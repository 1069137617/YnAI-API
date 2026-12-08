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
import { type ReactNode, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'
import { formatBytes, formatTimestampToDate } from '@/lib/format'

import { fetchWafRecordBody } from '../api'
import { wafRuleLabel } from '../lib/waf'
import type { WAFRecord } from '../types'

type WAFRecordDetailDialogProps = {
  record: WAFRecord | null
  onOpenChange: (open: boolean) => void
}

type WAFDetailFieldProps = {
  label: string
  children: ReactNode
}

/** 详情里的一行「字段名 + 值」。 */
function WAFDetailField(props: WAFDetailFieldProps) {
  return (
    <div className='grid gap-1 sm:grid-cols-[140px_minmax(0,1fr)]'>
      <dt className='text-muted-foreground text-xs'>{props.label}</dt>
      <dd className='font-mono text-xs [overflow-wrap:anywhere]'>
        {props.children}
      </dd>
    </div>
  )
}

/** 单条拦截记录：请求信息、请求体片段与触发规则。 */
export function WAFRecordDetailDialog(props: WAFRecordDetailDialogProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [fullBody, setFullBody] = useState<string | null>(null)
  const [bodyLoading, setBodyLoading] = useState(false)
  const [bodyError, setBodyError] = useState(false)
  const record = props.record

  // 换一条记录时丢掉上一条的正文，避免串记录。
  useEffect(() => {
    setFullBody(null)
    setBodyError(false)
    setBodyLoading(false)
  }, [record?.id])

  if (!record) return null

  // 内置规则按 ID 现算译文，自定义规则回退后端存的规则名；兜底成 ID 时不再重复打印。
  const ruleLabel = wafRuleLabel(t, record.rule_id, record.rule_name)
  const ruleText =
    ruleLabel === record.rule_id
      ? ruleLabel
      : `${ruleLabel} (${record.rule_id || '-'})`

  const loadFullBody = async (download: boolean) => {
    setBodyLoading(true)
    setBodyError(false)
    try {
      const blob = await fetchWafRecordBody(record.id, download)
      if (download) {
        const url = URL.createObjectURL(blob)
        const anchor = document.createElement('a')
        anchor.href = url
        anchor.download = `waf-body-${record.id}.body`
        anchor.click()
        URL.revokeObjectURL(url)
        return
      }
      setFullBody(await blob.text())
    } catch {
      setBodyError(true)
    } finally {
      setBodyLoading(false)
    }
  }

  return (
    <Dialog
      open
      onOpenChange={props.onOpenChange}
      title={t('Request details')}
      description={t('The record kept for this matched request.')}
      contentClassName='sm:max-w-3xl'
    >
      <dl className='grid gap-2'>
        <WAFDetailField label={t('Time')}>
          {formatTimestampToDate(record.created_at)}
        </WAFDetailField>
        <WAFDetailField label={t('IP')}>{record.ip || '-'}</WAFDetailField>
        <WAFDetailField label={t('Method')}>
          {record.method || '-'}
        </WAFDetailField>
        <WAFDetailField label={t('Path')}>{record.path || '-'}</WAFDetailField>
        <WAFDetailField label={t('Query')}>
          {record.query || '-'}
        </WAFDetailField>
        <div className='grid gap-1'>
          <dt className='text-muted-foreground text-xs'>{t('Request body')}</dt>
          <dd>
            {record.body ? (
              <pre className='bg-muted/60 max-h-64 overflow-auto rounded-md p-2 font-mono text-[11px] break-all whitespace-pre-wrap'>
                {record.body}
              </pre>
            ) : (
              <span className='text-muted-foreground text-xs'>
                {t('Not captured')}
              </span>
            )}
          </dd>
        </div>
        {record.body_file ? (
          <div className='grid gap-1'>
            <dt className='text-muted-foreground text-xs'>
              {t('Captured body file')}
            </dt>
            <dd className='space-y-2'>
              <div className='flex flex-wrap items-center gap-2 font-mono text-xs'>
                <span>{formatBytes(record.body_bytes, locale)}</span>
                {record.body_truncated ? (
                  <Badge variant='outline'>{t('Truncated at the limit')}</Badge>
                ) : null}
                <Button
                  type='button'
                  size='sm'
                  variant='outline'
                  disabled={bodyLoading}
                  onClick={() => void loadFullBody(false)}
                >
                  {t('View full body')}
                </Button>
                <Button
                  type='button'
                  size='sm'
                  variant='outline'
                  disabled={bodyLoading}
                  onClick={() => void loadFullBody(true)}
                >
                  {t('Download')}
                </Button>
              </div>
              {bodyError ? (
                <p role='alert' className='text-destructive text-xs'>
                  {t('The captured body file could not be read.')}
                </p>
              ) : null}
              {fullBody === null ? null : (
                <pre className='bg-muted/60 max-h-96 overflow-auto rounded-md p-2 font-mono text-[11px] break-all whitespace-pre-wrap'>
                  {fullBody}
                </pre>
              )}
            </dd>
          </div>
        ) : null}
        <WAFDetailField label={t('Rule')}>{ruleText}</WAFDetailField>
        <WAFDetailField label={t('Category')}>
          {record.category || '-'}
        </WAFDetailField>
        <WAFDetailField label={t('Severity')}>
          {record.severity || '-'}
        </WAFDetailField>
        <WAFDetailField label={t('Matched')}>
          {record.matched || '-'}
        </WAFDetailField>
        <WAFDetailField label={t('Action')}>
          {record.action === 'block' ? t('Blocked') : t('Monitored')}
        </WAFDetailField>
        <WAFDetailField label={t('Status')}>
          {String(record.status || '-')}
        </WAFDetailField>
        {record.action === 'monitor' ? (
          <WAFDetailField label={t('Status if blocked')}>
            {String(record.waf_status || '-')}
          </WAFDetailField>
        ) : null}
        <WAFDetailField label={t('User-Agent')}>
          {record.user_agent || '-'}
        </WAFDetailField>
        <WAFDetailField label={t('Host')}>{record.host || '-'}</WAFDetailField>
        <WAFDetailField label={t('Request ID')}>
          {record.request_id || '-'}
        </WAFDetailField>
      </dl>
    </Dialog>
  )
}
