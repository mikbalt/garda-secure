import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { I18nProvider } from '../../i18n/I18nProvider'
import { ToastProvider } from '../../components/toast/ToastProvider'
import type { Site } from '../../types'

const apiGet = vi.fn()
const post = vi.fn()
const put = vi.fn()
const del = vi.fn()
vi.mock('../../api/client', async (original) => ({
  ...(await original<typeof import('../../api/client')>()),
  apiGet: (...a: unknown[]) => apiGet(...a),
  default: { post: (...a: unknown[]) => post(...a), put: (...a: unknown[]) => put(...a), delete: (...a: unknown[]) => del(...a) },
}))
vi.mock('../../config', () => ({ config: { apiUrl: '/api/v1', demo: false, realms: [] } }))
const site = { id: 's1', name: 'Gate A' } as Site
vi.mock('../../context/site', () => ({ useSite: () => ({ sites: [site], site, isLoading: false, error: null }) }))
vi.mock('../../hooks/useAuth', () => ({ useAuth: () => ({ can: () => true }) }))

const { RulesTab } = await import('./RulesTab')
const { OpsRulesTab } = await import('./OpsRulesTab')

const wa = '628123456789'
const responses: Record<string, unknown> = {
  '/notifications/event-types': { event_types: ['sos', 'incident_high'], channels: ['email', 'whatsapp'] },
  '/notifications/channels': [
    { name: 'email', configured: true },
    { name: 'whatsapp', configured: false },
    { name: 'telegram', configured: true },
  ],
  '/notifications/rules': [{ id: 'r1', site_id: 's1', event_type: 'incident_high', channel: 'whatsapp', recipient: wa, enabled: true, created_at: '' }],
  '/notifications/ops-event-types': { event_types: ['ops_backup_failed', 'ops_backup_stale'], channels: ['email', 'whatsapp', 'telegram'] },
  '/settings/channels': { smtp: { host: 'smtp.local', from: 'ops@garda.test' } },
  '/notifications/ops-rules': [{ id: 'o1', event_type: 'ops_backup_failed', channel: 'whatsapp', recipient: wa, enabled: true, created_at: '' }],
}

async function show(tab: 'site' | 'ops') {
  render(
    <MemoryRouter>
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <I18nProvider>
          <ToastProvider>{tab === 'site' ? <RulesTab /> : <OpsRulesTab />}</ToastProvider>
        </I18nProvider>
      </QueryClientProvider>
    </MemoryRouter>,
  )
  await screen.findByText(`+${wa}`)
}
const click = (name: string | RegExp) => fireEvent.click(screen.getByRole('button', { name }))
const paths = () => apiGet.mock.calls.map((c) => c[0])

beforeEach(() => {
  cleanup()
  localStorage.setItem('sp.lang', 'en')
  for (const f of [apiGet, post, put, del]) f.mockReset().mockResolvedValue({})
  apiGet.mockImplementation((path: string) => Promise.resolve(responses[path]))
})

describe('RuleBoard through RulesTab (per site)', () => {
  it('lists the site rules with the channel registry and warns about an unalerted SOS', async () => {
    await show('site')
    expect(apiGet).toHaveBeenCalledWith('/notifications/rules', { site_id: 's1' })
    expect(screen.getByRole('list', { name: 'Delivery channels' })).toBeInTheDocument()
    expect(screen.getByText(/WhatsApp is not set up yet/)).toBeInTheDocument()
    expect(screen.getByText(/nobody is alerted yet when a guard presses SOS/)).toBeInTheDocument()
    expect(paths()).not.toContain('/settings/channels')
  })

  it('adds a recipient for the site, defaulting SOS to WhatsApp', async () => {
    await show('site')
    click('Add — SOS button pressed')
    expect(screen.getByRole('radio', { name: 'WhatsApp' })).toHaveAttribute('aria-checked', 'true')
    fireEvent.change(screen.getByRole('textbox', { name: 'Recipient' }), { target: { value: '+62 811 2222 3333' } })
    click(/^Add$/)
    await waitFor(() => expect(post).toHaveBeenCalledWith('/notifications/rules', { site_id: 's1', event_type: 'sos', channel: 'whatsapp', recipient: '6281122223333' }))
  })

  it('rejects an invalid recipient without calling the API', async () => {
    await show('site')
    click('Add — SOS button pressed')
    fireEvent.click(screen.getByRole('radio', { name: 'Email' }))
    const input = screen.getByRole('textbox', { name: 'Recipient' })
    fireEvent.change(input, { target: { value: 'not-an-email' } })
    click(/^Add$/)
    await waitFor(() => expect(input).toHaveAttribute('aria-invalid', 'true'))
    expect(input).toHaveAccessibleDescription(/A valid email address/)
    expect(post).not.toHaveBeenCalled()
  })

  it('pauses a recipient on the site endpoint', async () => {
    await show('site')
    fireEvent.click(screen.getByRole('switch', { name: `Pause alerts to +${wa}` }))
    await waitFor(() => expect(put).toHaveBeenCalledWith('/notifications/rules/r1', { enabled: false }))
  })
})

describe('RuleBoard through OpsRulesTab (install-wide)', () => {
  it('lists ops rules from the install-wide endpoints, without the site-only chrome', async () => {
    await show('ops')
    expect(screen.getByRole('heading', { name: 'Ops alerts' })).toBeInTheDocument()
    expect(screen.getAllByText('Nobody is alerted yet.')).toHaveLength(1)
    // Set-up state comes from the install-wide settings: SMTP is filled in, WhatsApp is not.
    expect(screen.getByText(/WhatsApp is not set up yet/)).toBeInTheDocument()
    expect(paths()).not.toContain('/notifications/channels')
    expect(screen.queryByRole('list', { name: 'Delivery channels' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Add recipient' })).toBeNull()
  })

  it('adds a recipient on a newer registry channel without a site_id', async () => {
    await show('ops')
    click('Add — Backup overdue')
    fireEvent.click(screen.getByRole('radio', { name: /telegram/i }))
    const input = screen.getByRole<HTMLInputElement>('textbox', { name: 'Recipient' })
    expect(input.type).toBe('text')
    expect(screen.getByText('Enter the recipient in the format this channel expects.')).toBeInTheDocument()
    fireEvent.change(input, { target: { value: '@ops_team' } })
    click(/^Add$/)
    await waitFor(() => expect(post).toHaveBeenCalledWith('/notifications/ops-rules', { event_type: 'ops_backup_stale', channel: 'telegram', recipient: '@ops_team' }))
  })

  it('removes a recipient after confirming', async () => {
    await show('ops')
    click(`Remove +${wa}`)
    const dialog = screen.getByRole('dialog', { name: 'Remove recipient?' })
    expect(dialog).toHaveTextContent('Backup failed')
    fireEvent.click(within(dialog).getByRole('button', { name: 'Delete' }))
    await waitFor(() => expect(del).toHaveBeenCalledWith('/notifications/ops-rules/o1'))
  })
})
