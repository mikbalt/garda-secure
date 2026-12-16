import { fireEvent, render, screen, within } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { I18nProvider } from '../../i18n/I18nProvider'
import { SiteContext } from '../../context/site'
import Overview from './index'
import type { SiteOverview } from '../../types'

const apiGet = vi.fn()
vi.mock('../../api/client', () => ({ apiGet: (...a: unknown[]) => apiGet(...a) }))
vi.mock('../../config', () => ({ config: { apiUrl: '/api/v1', demo: false, realms: [] } }))

const row = (name: string, client: string | null, over: Partial<SiteOverview> = {}): SiteOverview => ({
  site_id: `id-${name}`, site_name: name, client: client ? { id: client, name: client } : null,
  open_incidents: 0, missed_patrols: 0, absent_guards: 0, shifts_today: 0, active_patrols: 0, sla_breaches: 0, active_guards: 0,
  last_sealed_month: null, ...over,
})
const setSiteId = vi.fn()

function setup(rows: SiteOverview[]) {
  apiGet.mockResolvedValue(rows)
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <I18nProvider>
        <SiteContext.Provider value={{ sites: [], site: null, siteId: '', setSiteId, isLoading: false, error: null, retry: () => {} }}>
          <MemoryRouter initialEntries={['/overview']}>
            <Routes>
              <Route path="/overview" element={<Overview />} />
              <Route path="/incidents" element={<p>incidents page</p>} />
            </Routes>
          </MemoryRouter>
        </SiteContext.Provider>
      </I18nProvider>
    </QueryClientProvider>,
  )
}

const siteNames = (el: HTMLElement) => within(el).getAllByRole('row').slice(1).map((r) => within(r).getAllByRole('link')[0].textContent)

describe('Overview', () => {
  beforeEach(() => vi.clearAllMocks())

  it('adds up the locations and lists the worst client and location first', async () => {
    setup([
      row('Calm', 'Acme', { active_guards: 9, shifts_today: 9 }),
      row('Late', 'Acme', { missed_patrols: 1, open_incidents: 1 }),
      row('Worst', 'Beta', { open_incidents: 2, absent_guards: 3 }),
      row('Loose', null),
    ])
    const tables = await screen.findAllByRole('table')
    expect(tables.map(siteNames)).toEqual([['Worst'], ['Late', 'Calm'], ['Loose']])
    expect(screen.getAllByRole('heading', { level: 2 }).slice(0, 2).map((h) => h.textContent)).toEqual(['Beta', 'Acme'])
    expect(screen.getAllByRole('definition').map((d) => d.textContent)).toEqual(['3', '1', '3'])
  })

  it('opens the page behind a count for that location', async () => {
    setup([row('Gate', 'Acme', { open_incidents: 2 }), row('Dock', 'Acme')])
    fireEvent.click(await screen.findByRole('link', { name: /2 — Gate/ }))
    expect(setSiteId).toHaveBeenCalledWith('id-Gate')
    expect(screen.getByText('incidents page')).toBeInTheDocument()
  })

  it('says so when there is no location', async () => {
    setup([])
    expect(await screen.findByText(/(no active location|Belum ada lokasi aktif)/)).toBeInTheDocument()
  })
})
