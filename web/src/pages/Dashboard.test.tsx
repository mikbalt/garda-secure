import { act, render, screen } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { I18nProvider } from '../i18n/I18nProvider'
import type { Site } from '../types'

const apiGet = vi.fn()
vi.mock('../api/client', () => ({ apiGet: (...a: unknown[]) => apiGet(...a), default: {} }))
vi.mock('../config', () => ({ config: { apiUrl: '/api/v1', demo: false, realms: [] } }))
vi.mock('../hooks/useAuth', () => ({ useAuth: () => ({ can: () => true }) }))
vi.mock('../hooks/useSetupProgress', () => ({ useSetupProgress: () => ({ enabled: false }) }))
vi.mock('../components/PushNudge', () => ({ PushNudge: () => null }))
vi.mock('./dashboard/WeeklyChart', () => ({ default: () => null }))
const site = { id: 's1', name: 'Gudang Cikarang', timezone: 'Asia/Jakarta' } as Site
const other = { id: 's2', name: 'Kantor Pusat', timezone: 'Asia/Jakarta' } as Site
vi.mock('../context/site', () => ({ useSite: () => ({ site, sites: [site, other], siteId: 's1' }) }))
vi.mock('../components/RequireSite', () => ({ RequireSite: ({ children }: { children: (s: Site) => unknown }) => children(site) }))
let connected = false
vi.mock('../hooks/usePatrolLive', async (orig) => ({ ...(await orig<object>()), usePatrolLive: () => ({ connected }) }))

const { default: Dashboard } = await import('./Dashboard')

let activeSos: unknown[] = []

function renderHome() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <I18nProvider>
        <MemoryRouter>
          <Dashboard />
        </MemoryRouter>
      </I18nProvider>
    </QueryClientProvider>,
  )
}

beforeEach(() => {
  activeSos = []
  apiGet.mockReset().mockImplementation(async (path: string) => (path === '/sos/active' ? activeSos : []))
})

describe('live patrol polling on the dashboard (TAQ-138)', () => {
  const liveCalls = () => apiGet.mock.calls.filter(([path]) => path === '/patrol/live').length

  async function pollsIn(ms: number) {
    renderHome()
    await act(async () => {})
    const first = liveCalls()
    await act(async () => vi.advanceTimersByTimeAsync(ms))
    return liveCalls() - first
  }

  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('polls every 10 s while the socket is down', async () => {
    connected = false
    expect(await pollsIn(30_000)).toBe(3)
  })

  it('backs off to the 60 s safety poll while the socket is up (D-062)', async () => {
    connected = true
    expect(await pollsIn(59_000)).toBe(0)
  })
})

describe('home "Perlu tindakan" card and open SOS (TAQ-148)', () => {
  const minutesAgo = (m: number) => new Date(Date.now() - m * 60_000).toISOString()
  const alert = (id: string, siteId: string, m: number) => ({ id, guard_id: 'g1', site_id: siteId, fired_at: minutesAgo(m), received_at: minutesAgo(m), flags: null })

  it('says "Semua aman" only when no SOS is open', async () => {
    renderHome()
    expect(await screen.findByText(/Semua aman/)).toBeInTheDocument()
  })

  it('shows the most recent open SOS instead of "Semua aman"', async () => {
    activeSos = [alert('a1', 's2', 4), alert('a2', 's1', 9), alert('a3', 's1', 30)]
    renderHome()
    expect(await screen.findByText('SOS aktif: Kantor Pusat — 4 menit yang lalu')).toBeInTheDocument()
    expect(screen.getByText(/\+2 SOS lainnya/)).toBeInTheDocument()
    expect(screen.queryByText(/Semua aman/)).not.toBeInTheDocument()
  })
})
