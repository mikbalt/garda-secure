import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { describe, expect, it, vi } from 'vitest'
import { I18nProvider } from '../../i18n/I18nProvider'
import type { Site } from '../../types'

const put = vi.fn((_path: string, body: unknown) => Promise.resolve({ data: body }))
vi.mock('../../api/client', () => ({
  apiErrorCode: () => undefined,
  apiGet: () => Promise.resolve([]),
  default: { put: (path: string, body: unknown) => put(path, body) },
}))
vi.mock('../../config', () => ({ config: { apiUrl: '/api/v1', demo: false, realms: [] } }))
vi.mock('../../context/site', () => ({ useSite: () => ({ setSiteId: vi.fn() }) }))
vi.mock('../../components/toast/context', () => ({ useToast: () => ({ success: vi.fn(), error: vi.fn(), info: vi.fn() }) }))

const { SiteModal } = await import('./SiteModal')

const site = {
  id: 's1',
  name: 'Gudang',
  timezone: 'Asia/Jakarta',
  config_json: { clock_window_minutes: 15, late_grace_minutes: 5, early_out_grace_minutes: 5, absent_after_minutes: 30, idle_lock_minutes: 5, language: 'id', scan_radius_m: 80 },
} as unknown as Site

function mount() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <I18nProvider>
        <SiteModal site={site} onClose={vi.fn()} />
      </I18nProvider>
    </QueryClientProvider>,
  )
  return screen.getByLabelText(/Radius pindai/) as HTMLInputElement
}

describe('scan radius field (TAQ-133)', () => {
  it('shows the stored radius and saves the edited one', async () => {
    const radius = mount()
    expect(radius.value).toBe('80')
    fireEvent.change(radius, { target: { value: '300' } })
    fireEvent.click(screen.getByRole('button', { name: 'Simpan' }))
    await waitFor(() => expect(put).toHaveBeenCalled())
    expect(put.mock.calls[0][0]).toBe('/sites/s1')
    expect((put.mock.calls[0][1] as { config_json: { scan_radius_m: number } }).config_json.scan_radius_m).toBe(300)
  })

  it('refuses a radius above 5000 m, the API limit', () => {
    put.mockClear()
    fireEvent.change(mount(), { target: { value: '5001' } })
    fireEvent.click(screen.getByRole('button', { name: 'Simpan' }))
    expect(screen.getByText(/0–5000/)).toBeInTheDocument()
    expect(put).not.toHaveBeenCalled()
  })
})
