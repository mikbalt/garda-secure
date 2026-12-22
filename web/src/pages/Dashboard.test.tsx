import { act, render } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { I18nProvider } from '../i18n/I18nProvider'

const apiGet = vi.fn()
vi.mock('../api/client', () => ({ apiGet: (...a: unknown[]) => apiGet(...a), default: {} }))
vi.mock('../config', () => ({ config: { apiUrl: '/api/v1', demo: false, realms: [] } }))
vi.mock('../hooks/useAuth', () => ({ useAuth: () => ({ can: () => true }) }))
vi.mock('../components/RequireSite', () => ({
  RequireSite: ({ children }: { children: (s: object) => unknown }) => children({ id: 's1', name: 'Gudang', timezone: 'Asia/Jakarta' }),
}))
vi.mock('../hooks/useSetupProgress', () => ({ useSetupProgress: () => ({ next: null }) }))
vi.mock('../components/PushNudge', () => ({ PushNudge: () => null }))
vi.mock('./dashboard/WeeklyChart', () => ({ default: () => null }))
let connected = false
vi.mock('../hooks/usePatrolLive', async (orig) => ({ ...(await orig<object>()), usePatrolLive: () => ({ connected }) }))

const { default: Dashboard } = await import('./Dashboard')

const liveCalls = () => apiGet.mock.calls.filter(([path]) => path === '/patrol/live').length

async function pollsIn(ms: number) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <I18nProvider>
        <MemoryRouter>
          <Dashboard />
        </MemoryRouter>
      </I18nProvider>
    </QueryClientProvider>,
  )
  await act(async () => {})
  const first = liveCalls()
  await act(async () => vi.advanceTimersByTimeAsync(ms))
  return liveCalls() - first
}

beforeEach(() => {
  vi.useFakeTimers()
  apiGet.mockReset().mockResolvedValue([])
})
afterEach(() => vi.useRealTimers())

describe('live patrol polling on the dashboard (TAQ-138)', () => {
  it('polls every 10 s while the socket is down', async () => {
    connected = false
    expect(await pollsIn(30_000)).toBe(3)
  })

  it('backs off to the 60 s safety poll while the socket is up (D-062)', async () => {
    connected = true
    expect(await pollsIn(59_000)).toBe(0)
  })
})
