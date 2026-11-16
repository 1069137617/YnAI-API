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
import { createFileRoute, redirect } from '@tanstack/react-router'

import { RequestPolicies } from '@/features/system-settings/request-policies'
import { POLICY_SECTION_IDS } from '@/features/system-settings/request-policies/section-registry'

export const Route = createFileRoute(
  '/_authenticated/system-settings/request-policies/$section'
)({
  beforeLoad: ({ params }) => {
    // yn: filtering 分区仍然存在（内建敏感词检查，上游 rc.49 才把它改成
    // request-processing 的插件实例），所以不走上游那条跳转。
    if (!(POLICY_SECTION_IDS as readonly string[]).includes(params.section)) {
      throw redirect({
        to: '/system-settings/request-policies/$section',
        params: { section: 'routing' },
        replace: true,
      })
    }
  },
  component: RequestPolicies,
})
