import { render, screen } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { I18nProvider } from '../i18n/I18nProvider'

// Selected site in Jakarta (UTC+7); the other site in Jayapura (UTC+9).
const jakarta = { id: 'jkt', name: 'Jakarta', timezone: 'Asia/Jakarta' }
const jayapura = { id: 'jyp', name: 'Jayapura', timezone: 'Asia/Jayapura' }
const at = '2026-12-22T01:00:00Z'
const base = { ip: '', user_agent: '', status_code: 200, roles: ['admin'], user_id: 'u', created_at: at, method: 'PUT' }

vi.mock('../api/client', () => ({
  apiErrorCode: () => undefined,
  apiGet: (path: string) =>
    Promise.resolve(
      path === '/audit'
        ? {
            rows: [
              { ...base, id: 'a1', action: 'PUT /sites/:id', route: '/api/v1/sites/:id', resource_type: 'sites', resource_id: 'jyp' },
              { ...base, id: 'a2', action: 'PUT /settings', route: '/api/v1/settings/x' },
            ],
            limit: 50,
            offset: 0,
            has_more: false,
          }
        : [{ id: 'n1', site_id: 'jyp', event_type: 'sos', channel: 'email', recipient: 'a@b.c', subject: 'SOS', body: '', status: 'sent', attempts: 1, created_at: at }],
    ),
  default: {},
}))
vi.mock('../config', () => ({ config: { apiUrl: '/api/v1', demo: false, realms: [] } }))
vi.mock('../context/site', () => ({ useSite: () => ({ sites: [jakarta, jayapura], site: jakarta, siteId: 'jkt' }) }))
vi.mock('../components/toast/context', () => ({ useToast: () => ({ success: vi.fn() }), useErrorToast: () => vi.fn() }))

const { default: Audit } = await import('./Audit')
const { LogTab } = await import('./settings/LogTab')

function mount(ui: React.ReactNode) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <I18nProvider>
        <MemoryRouter>{ui}</MemoryRouter>
      </I18nProvider>
    </QueryClientProvider>,
  )
}

describe("realm-wide lists use each row's own site time zone (TAQ-132)", () => {
  it('formats a delivery of the Jayapura site in Jayapura time', async () => {
    mount(<LogTab />)
    await screen.findByText('Jayapura · SOS')
    expect(screen.queryByText(/08\.00$/)).toBeNull()
    expect(screen.getByText(/10\.00$/)).toBeInTheDocument()
  })

  it('formats an audit row about the Jayapura site in Jayapura time, a row with no site in the selected one', async () => {
    mount(<Audit />)
    expect(await screen.findAllByText(/08\.00$/)).toHaveLength(1)
    expect(screen.getByText(/10\.00$/)).toBeInTheDocument()
  })
})
