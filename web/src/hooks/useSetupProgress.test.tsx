import { renderHook, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Site } from '../types'

const get = vi.fn()
vi.mock('../api/client', async (load) => ({ ...(await load<typeof import('../api/client')>()), apiGet: (...a: unknown[]) => get(...a) }))
vi.mock('./useAuth', () => ({ useAuth: () => ({ user: { realm: 'vendor' }, can: () => true }) }))
const gudang = { id: 's1', name: 'Gudang', timezone: 'Asia/Jakarta' } as Site
vi.mock('../context/site', () => ({ useSite: () => ({ sites: [gudang], site: gudang, siteId: 's1', isLoading: false }) }))

const { useSetupProgress } = await import('./useSetupProgress')

let data: Record<string, unknown>
beforeEach(() => {
  // A finished wizard.
  data = {
    '/patrol/routes': [{ id: 'r1', name: 'Keliling', active: true, checkpoints: [{ id: 'k1' }] }],
    '/guards': [
      { id: 'g1', name: 'Budi', status: 'active', has_pin: true },
      { id: 'g2', name: 'Andi', status: 'active', has_pin: true },
    ],
    '/devices': [{ id: 'd1', name: 'Pos 1', status: 'active', site_id: 's1' }],
    '/patrol/sessions': [{ session_id: 'p1', route_id: 'r1', status: 'completed', scanned_count: 1, total_checkpoints: 1 }],
    '/notifications/rules': [{ id: 'n1' }],
    '/shift-templates': [{ id: 't1' }],
    '/device-accounts': [],
  }
  get.mockReset().mockImplementation((url: string) => Promise.resolve(data[url]))
})

function progress() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>
  return renderHook(() => useSetupProgress(), { wrapper })
}

// The sidebar card and the dashboard strip must say what the wizard says.
describe('setup progress', () => {
  it('is complete when the wizard is', async () => {
    const { result } = progress()
    await waitFor(() => expect(result.current.isLoading).toBe(false))
    expect(result.current.complete).toBe(true)
  })

  it('waits for the test patrol, as the wizard does', async () => {
    data['/patrol/sessions'] = []
    const { result } = progress()
    await waitFor(() => expect(result.current.isLoading).toBe(false))
    expect(result.current.complete).toBe(false)
    expect(result.current.next).toBe('qr')
  })

  it('points at the same next step as the wizard', async () => {
    data['/guards'] = [{ id: 'g1', name: 'Budi', status: 'active', has_pin: true }, { id: 'g2', name: 'Andi', status: 'active', has_pin: false }]
    const { result } = progress()
    await waitFor(() => expect(result.current.isLoading).toBe(false))
    expect(result.current.next).toBe('guard')
  })
})
