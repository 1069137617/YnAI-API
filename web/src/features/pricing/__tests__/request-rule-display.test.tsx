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
import { render, screen } from '@testing-library/react'
import { expect, it, vi } from 'vitest'

import { DynamicPricingBreakdown } from '../components/dynamic-pricing-breakdown'

vi.mock('@visactor/react-vchart', () => ({ VChart: () => null }))

const peakCondition =
  'hour("Asia/Shanghai") >= 9 && hour("Asia/Shanghai") < 12 && weekday("Asia/Shanghai") >= 1 && weekday("Asia/Shanghai") < 6'
const eveningCondition =
  'hour("Asia/Shanghai") >= 14 && hour("Asia/Shanghai") < 18 && weekday("Asia/Shanghai") >= 1 && weekday("Asia/Shanghai") < 6'
const billingExpr = `(tier("standard", p * 2 + c * 6.5 + cr * 0.05)) * (${peakCondition} ? 1.6 : 1) * (${eveningCondition} ? 1.6 : 1)`

it('renders model-square request rules with the same time windows as the log details card', () => {
  render(<DynamicPricingBreakdown billingExpr={billingExpr} />)

  expect(
    screen.getAllByText('Mon–Fri 09:00–12:00 (Asia/Shanghai)').length
  ).toBeGreaterThan(0)
  expect(
    screen.getAllByText('Mon–Fri 14:00–18:00 (Asia/Shanghai)').length
  ).toBeGreaterThan(0)
  // 结构化成对的时间条件不应再退化成逐条拼接的原文。
  expect(screen.queryByText(/Hour 9:00~12:00/)).not.toBeInTheDocument()
  expect(screen.queryByText(/Weekday 1:00~6:00/)).not.toBeInTheDocument()
})

it('matches the settlement trace rendering when request rules come from a log', () => {
  const { container: fromExpr } = render(
    <DynamicPricingBreakdown billingExpr={billingExpr} />
  )
  const { container: fromTrace } = render(
    <DynamicPricingBreakdown
      compact
      billingExpr={billingExpr}
      requestRules={[
        { cond: peakCondition, multiplier: 1.6, matched: false },
        { cond: eveningCondition, multiplier: 1.6, matched: false },
      ]}
    />
  )

  const rulesText = (html: HTMLElement) =>
    [...html.querySelectorAll('li')].map((item) =>
      (item.textContent || '').replaceAll(/\s+/g, ' ').trim()
    )

  expect(rulesText(fromExpr)).toEqual(rulesText(fromTrace))
})
