import { render, screen } from '@testing-library/react'
import type { ReactNode } from 'react'
import { MemoryRouter, Outlet, useLocation } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'

vi.mock('./components/Layout', () => ({ Layout: () => <Outlet /> }))
vi.mock('./components/ProtectedRoute', () => ({ ProtectedRoute: ({ children }: { children: ReactNode }) => children }))
vi.mock('./pages/Onboarding', () => ({ default: () => <p>wizard</p> }))

const { AppRoutes } = await import('./App')

function Where() {
  return <output>{useLocation().pathname}</output>
}

describe('routes', () => {
  // The separate checklist page was merged into the wizard: old links and bookmarks land there.
  it('sends the old setup checklist to the setup wizard', async () => {
    render(
      <MemoryRouter initialEntries={['/setup']}>
        <AppRoutes />
        <Where />
      </MemoryRouter>,
    )
    expect(await screen.findByText('wizard')).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('/setup/wizard')
  })
})
