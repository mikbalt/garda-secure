import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { I18nProvider } from '../i18n/I18nProvider'

const put = vi.fn()
let brandingEnabled = true
vi.mock('../api/client', () => ({
  apiErrorCode: () => undefined,
  apiGet: (path: string) =>
    Promise.resolve(
      path === '/me' ? { branding_enabled: brandingEnabled } : path === '/clients' ? [{ id: 'c1', name: 'PT Maju', active: true, created_at: '2026-12-16T00:00:00Z' }] : []
    ),
  default: { put: (...a: unknown[]) => put(...a) },
}))
vi.mock('../config', () => ({ config: { apiUrl: '/api/v1', demo: false, realms: [] } }))
vi.mock('../hooks/useAuth', () => ({ useAuth: () => ({ can: (cap: string) => cap === 'manageRealmSettings' }) }))
vi.mock('../components/toast/context', () => ({ useToast: () => ({ success: vi.fn(), error: vi.fn(), info: vi.fn() }), useErrorToast: () => vi.fn() }))
vi.mock('./settings/SitesTab', () => ({ SitesTab: () => <p>sites tab</p> }))

const { default: Settings } = await import('./Settings')

function Where() {
  const { pathname, search } = useLocation()
  return <output aria-label="url">{pathname + search}</output>
}

function mount(url = '/settings?tab=clients') {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <I18nProvider>
        <MemoryRouter initialEntries={[url]}>
          <Routes>
            <Route path="/settings/:bucket?/:page?" element={<Settings />} />
          </Routes>
          <Where />
        </MemoryRouter>
      </I18nProvider>
    </QueryClientProvider>
  )
}

beforeEach(() => {
  put.mockReset().mockResolvedValue({ data: {} })
  brandingEnabled = true
})

describe('settings buckets (D-192)', () => {
  it('sends an old ?tab= link to its bucket page and keeps ?new=1', async () => {
    mount('/settings?tab=clients&new=1')
    expect(await screen.findByRole('button', { name: 'Merek — PT Maju' })).toBeInTheDocument()
    expect(screen.getByLabelText('url')).toHaveTextContent('/settings/company/clients?new=1')
    expect(screen.getAllByRole('button', { name: /^Perusahaan/ })[0]).toHaveAttribute('aria-current', 'page')
  })

  it('opens the first page of the first bucket at /settings', async () => {
    mount('/settings')
    expect(await screen.findByText('sites tab')).toBeInTheDocument()
    expect(screen.getByLabelText('url')).toHaveTextContent(/^\/settings\/locations\/sites$/)
    expect(screen.getByRole('tab', { name: 'Tablet' })).toHaveAttribute('aria-selected', 'false')
  })

  it('shows a realm admin the explanation for an install-wide page', async () => {
    mount('/settings/alerts/channels')
    expect(await screen.findByText('Pengaturan seluruh instalasi', { selector: 'h2' })).toBeInTheDocument()
    expect(screen.getByLabelText('url')).toHaveTextContent('/settings/system/platform')
  })
})

describe('client company branding (D-140)', () => {
  it('has no client companies section on an install without VENDOR_REALM', async () => {
    brandingEnabled = false
    mount()
    expect(await screen.findByText('sites tab')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /^Perusahaan/ })).toBeNull()
  })

  it('refuses a bad colour, then sends name, colour and logo', async () => {
    mount()
    fireEvent.click(await screen.findByRole('button', { name: 'Merek — PT Maju' }))
    fireEvent.change(screen.getByLabelText(/Nama yang tampil/), { target: { value: ' Maju ' } })
    fireEvent.change(screen.getByLabelText(/Warna/), { target: { value: 'red' } })
    fireEvent.click(screen.getByRole('button', { name: 'Simpan' }))
    expect(await screen.findByText(/Pakai kode hex/)).toBeInTheDocument()
    expect(put).not.toHaveBeenCalled()

    const logo = new File(['x'], 'logo.png', { type: 'image/png' })
    fireEvent.change(screen.getByLabelText(/Warna/), { target: { value: '#1A2B3C' } })
    fireEvent.change(screen.getByLabelText(/^Logo/), { target: { files: [logo] } })
    fireEvent.click(screen.getByRole('button', { name: 'Simpan' }))
    await waitFor(() => expect(put).toHaveBeenCalledWith('/clients/c1/brand', expect.any(FormData), expect.anything()))
    const form = put.mock.calls[0][1] as FormData
    expect([form.get('brand_name'), form.get('brand_primary_hex'), (form.get('logo') as File).name]).toEqual(['Maju', '#1A2B3C', 'logo.png'])
  })
})
