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
import { useRouterState } from '@tanstack/react-router'
import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'

import { applyDocumentSeo } from '@/lib/seo'
import { useSystemConfigStore } from '@/stores/system-config-store'

// useDocumentSeo 让标签页标题与 <html lang> 跟随当前路由与界面语言。
// 首屏由服务端注入（middleware/frontend_seo.go），这里只负责之后的变化。
export function useDocumentSeo(): void {
  const pathname = useRouterState({
    select: (state) => state.location.pathname,
  })
  const systemName = useSystemConfigStore((state) => state.config.systemName)
  const { t, i18n } = useTranslation()

  useEffect(() => {
    applyDocumentSeo({
      pathname,
      systemName,
      translate: t,
      language: i18n.resolvedLanguage,
    })
  }, [pathname, systemName, t, i18n.resolvedLanguage])
}
