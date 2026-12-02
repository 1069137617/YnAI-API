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
import { Switch } from '@/components/ui/switch'
import { TitledCard } from '@/components/ui/titled-card'

import { WAF_BUILTIN_RULES } from '../lib/waf'
import type { WAFRuleSwitches, WAFSettings } from '../types'

type WAFRulesCardProps = {
  rules: WAFRuleSwitches
  saving: boolean
  onApply: (patch: Partial<WAFSettings>) => void
}

/** 内置规则卡片：9 个开关，改动即保存。 */
export function WAFRulesCard(props: WAFRulesCardProps) {
  const { t } = useTranslation()

  return (
    <TitledCard
      title={t('Built-in rules')}
      description={t(
        'Every rule inspects requests at the gateway. Changes are saved immediately.'
      )}
      disableHoverEffect
    >
      <ul className='divide-y'>
        {WAF_BUILTIN_RULES.map((rule) => {
          const name = t(rule.name)
          return (
            <li
              key={rule.id}
              className='flex flex-wrap items-start justify-between gap-3 py-3 first:pt-0 last:pb-0'
            >
              <div className='min-w-0 space-y-1'>
                <div className='flex flex-wrap items-center gap-2'>
                  <span className='text-sm font-medium'>{name}</span>
                  <Badge
                    variant={
                      rule.severity === 'high' ? 'destructive' : 'warning'
                    }
                  >
                    {rule.severity === 'high' ? t('High') : t('Medium')}
                  </Badge>
                </div>
                <p className='text-muted-foreground text-xs'>
                  {t(rule.description)}
                </p>
              </div>
              <Switch
                aria-label={t('Enable {{rule}}', { rule: name })}
                checked={props.rules[rule.id]}
                disabled={props.saving}
                onCheckedChange={(checked) =>
                  props.onApply({
                    rules: { ...props.rules, [rule.id]: checked },
                  })
                }
              />
            </li>
          )
        })}
      </ul>
    </TitledCard>
  )
}
