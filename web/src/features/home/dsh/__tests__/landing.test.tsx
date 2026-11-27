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
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, within } from '@testing-library/react'
import { expect, it, vi } from 'vitest'

import { DshHome } from '../index'

vi.mock('@/hooks/use-status', () => ({
  useStatus: () => ({
    status: { docs_link: 'https://docs.example.com' },
  }),
}))

const STUB_PATHS = ['/sign-up', '/sign-in', '/pricing', '/dashboard'] as const

async function renderLanding(isAuthenticated: boolean) {
  const rootRoute = createRootRoute()
  const indexRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/',
    component: () => <DshHome isAuthenticated={isAuthenticated} />,
  })
  const stubRoutes = STUB_PATHS.map((path) =>
    createRoute({
      getParentRoute: () => rootRoute,
      path,
      component: () => null,
    })
  )
  const router = createRouter({
    routeTree: rootRoute.addChildren([indexRoute, ...stubRoutes]),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })

  await router.load()
  const view = render(<RouterProvider router={router} />)
  const hero = await screen.findByRole('heading', {
    level: 1,
    name: /Unified API Gateway for/i,
  })
  return { view, hero }
}

it('renders the request path in its original lowercase form', async () => {
  await renderLanding(false)

  expect(screen.getByText('/v1/chat/completions')).toBeVisible()
  expect(screen.queryByText('/V1/CHAT/COMPLETIONS')).toBeNull()
})

it('shows the first-token latency of 1.62s in the response preview', async () => {
  await renderLanding(false)

  expect(screen.getByText(/First token/)).toHaveTextContent('1.62s')
  expect(screen.getByText(/1\.62 秒/)).toBeVisible()
})

it('points anonymous visitors at sign-up and the pricing page', async () => {
  const { hero } = await renderLanding(false)
  const heroRegion = hero.closest('section')

  expect(heroRegion).not.toBeNull()
  expect(
    within(heroRegion as HTMLElement).getByRole('link', {
      name: /Get Started/,
    })
  ).toHaveAttribute('href', '/sign-up')
  expect(screen.getByRole('link', { name: /View Pricing/ })).toHaveAttribute(
    'href',
    '/pricing'
  )
})

it('points signed-in visitors at the dashboard instead of sign-up', async () => {
  await renderLanding(true)

  expect(screen.queryByRole('link', { name: /Get Started/ })).toBeNull()
  const dashboardLinks = screen.getAllByRole('link', {
    name: /Go to Dashboard/,
  })
  expect(dashboardLinks.length).toBeGreaterThan(0)
  expect(
    dashboardLinks.every((link) => link.getAttribute('href') === '/dashboard')
  ).toBe(true)
})
