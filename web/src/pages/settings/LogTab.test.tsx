import { render, screen } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { I18nProvider } from '../../i18n/I18nProvider'

const site = { id: 's1', name: 'Gudang', timezone: 'Asia/Jakarta' }
const at = '2026-12-22T11:37:02Z'
const row = { site_id: 's1', event_type: 'sos', subject: '[SOS] Budi', body: '', status: 'queued', attempts: 3, created_at: at }

vi.mock('../../api/client', () => ({
  apiErrorCode: () => undefined,
  apiGet: () =>
    Promise.resolve([
      // The worker stores a reason code (TAQ-146); old rows may still hold raw English text.
      { ...row, id: 'n1', channel: 'whatsapp', recipient: '6281234567890', last_error: 'not_configured' },
      { ...row, id: 'n2', channel: 'whatsapp', recipient: '6289876543210', last_error: 'channel is not configured: WhatsApp token and phone number ID are required' },
    ]),
  default: {},
}))
vi.mock('../../config', () => ({ config: { apiUrl: '/api/v1', demo: false, realms: [] } }))
vi.mock('../../context/site', () => ({ useSite: () => ({ sites: [site], site, siteId: 's1' }) }))
vi.mock('../../components/toast/context', () => ({ useToast: () => ({ success: vi.fn() }), useErrorToast: () => vi.fn() }))

const { LogTab } = await import('./LogTab')

describe('a failed WhatsApp delivery in the notification log (TAQ-146)', () => {
  it('tells the admin in Indonesian what to do, never the raw English error', async () => {
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <I18nProvider>
          <MemoryRouter>
            <LogTab />
          </MemoryRouter>
        </I18nProvider>
      </QueryClientProvider>,
    )
    const msgs = await screen.findAllByText(/^Pengiriman WhatsApp gagal\. Coba lagi atau hubungi vendor\./)
    expect(msgs).toHaveLength(2)
    expect(msgs[0]).toHaveTextContent('Saluran belum diatur.')
    expect(screen.queryByText(/channel is not configured/)).toBeNull()
  })
})
