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
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import {
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from '@/components/ui/sidebar'
import { Skeleton } from '@/components/ui/skeleton'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'
import { cn } from '@/lib/utils'

type SystemBrandProps = {
  defaultName?: string
  defaultVersion?: string
  /**
   * Visual layout:
   * - 'sidebar': stacked card style (used inside the sidebar header).
   * - 'inline': compact horizontal pill (used inside the top app bar).
   */
  variant?: 'sidebar' | 'inline'
}

/**
 * System brand component
 * Displays current system logo + name.
 * - inline: compact pill in the top app bar; clicking navigates to home (/)
 * - sidebar: stacked card in the sidebar header (display only)
 */
export function SystemBrand(props: SystemBrandProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const { logo, systemName, brandReady, loading } = useSystemConfig()

  const variant = props.variant ?? 'sidebar'
  // 品牌还没落定（首访且页面没被服务端注入）时先画骨架，别先渲染默认站点名
  // 和默认 logo，否则加载期间会闪一下上游默认品牌。
  const brandPending = loading && !brandReady && !status?.system_name
  const displayName = status?.system_name || systemName || props.defaultName
  const displayLogo = status?.logo || logo
  const version =
    status?.version || props.defaultVersion || t('Unknown version')

  if (variant === 'inline') {
    return (
      <Link
        to='/'
        aria-label={t('Go to home')}
        className={cn(
          'text-foreground inline-flex h-7 min-w-0 items-center gap-1.5 rounded-md px-1.5 text-sm font-medium transition-colors outline-none select-none',
          'hover:bg-accent focus-visible:ring-ring/40 focus-visible:ring-2'
        )}
      >
        <div className='flex size-5 shrink-0 items-center justify-center overflow-hidden rounded-md'>
          {brandPending ? (
            <Skeleton className='size-full rounded-md' />
          ) : (
            <img
              src={displayLogo}
              alt={t('Logo')}
              className='size-full rounded-md object-cover'
            />
          )}
        </div>
        {brandPending ? (
          <Skeleton className='h-3.5 w-20' />
        ) : (
          <span className='max-w-[12rem] truncate'>{displayName}</span>
        )}
      </Link>
    )
  }

  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <SidebarMenuButton
          size='lg'
          className='hover:text-sidebar-foreground active:text-sidebar-foreground cursor-default hover:bg-transparent active:bg-transparent'
          render={<div />}
        >
          <div className='flex aspect-square size-8 items-center justify-center overflow-hidden rounded-lg'>
            {brandPending ? (
              <Skeleton className='size-full rounded-lg' />
            ) : (
              <img
                src={displayLogo}
                alt={t('Logo')}
                className='size-full rounded-lg object-cover'
              />
            )}
          </div>
          <div className='grid flex-1 text-start text-sm leading-tight group-data-[collapsible=icon]:hidden'>
            {brandPending ? (
              <Skeleton className='h-3.5 w-24' />
            ) : (
              <span className='truncate font-semibold'>{displayName}</span>
            )}
            <span className='truncate text-xs'>{version}</span>
          </div>
        </SidebarMenuButton>
      </SidebarMenuItem>
    </SidebarMenu>
  )
}
