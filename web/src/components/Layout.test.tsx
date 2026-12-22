import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { I18nProvider } from '../i18n/I18nProvider'

let restricted = false
vi.mock('../config', () => ({ config: { apiUrl: '/api/v1', demo: false, realms: [] } }))
vi.mock('../hooks/useAuth', () => ({
  useAuth: () => ({ user: { username: 'admin', roles: ['admin'], realmLabel: 'Demo' }, can: () => true, logout: vi.fn(), switchOrganisation: vi.fn(), multiRealm: false }),
}))
vi.mock('../hooks/useMe', () => ({ useMe: () => ({ data: { sites_restricted: restricted, sites: restricted ? ['s1'] : [] } }) }))
vi.mock('../hooks/useSetupProgress', () => ({ useSetupProgress: () => ({ enabled: false }) }))
vi.mock('../hooks/usePush', () => ({ useServiceWorkerNavigation: () => {} }))
vi.mock('../context/site', () => ({ useSite: () => ({ sites: [{ id: 's1', name: 'Gudang' }], site: { id: 's1', name: 'Gudang' }, setSiteId: vi.fn(), isLoading: false }) }))
vi.mock('./SosBanner', () => ({ SosBanner: () => null }))

const { Layout } = await import('./Layout')

function navLinks() {
  render(
    <I18nProvider>
      <MemoryRouter>
        <Layout />
      </MemoryRouter>
    </I18nProvider>,
  )
  return screen.getByRole('navigation').querySelectorAll('a[href="/audit"]')
}

describe('Audit menu item (TAQ-119)', () => {
  it('is shown to a realm-wide admin', () => {
    restricted = false
    expect(navLinks()).toHaveLength(1)
  })

  it('is hidden from a site-limited admin, whom GET /audit refuses (D-092)', () => {
    restricted = true
    expect(navLinks()).toHaveLength(0)
  })
})
