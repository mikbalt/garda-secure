import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { I18nProvider } from '../../i18n/I18nProvider'
import { Bootstrap } from '../../bootstrap/Bootstrap'
import apiClient from '../../api/client'

vi.mock('../../config', () => ({
  config: { apiUrl: '/api/v1', keycloakUrl: '/auth', keycloakClientId: 'securepatrol-web', realms: [], demo: true, demoRefused: false, idleLogoutMinutes: 0 },
}))

// The demo app boots on the in-browser mock API and every page in the main menu renders (admin, the demo default role).
describe('demo app', () => {
  it('boots on the sample data and renders every tab of the main menu', async () => {
    // Pages show an inline error on a failed query and still render their h1, so fail on any mock error (status >= 400, no handler, a throwing handler).
    const failures: string[] = []
    let inFlight = 0
    apiClient.interceptors.request.use((req) => {
      inFlight++
      return req
    })
    apiClient.interceptors.response.use((res) => {
      inFlight--
      return res
    }, (err: { config?: { method?: string; url?: string }; response?: { status: number; data?: { error?: string } }; message?: string }) => {
      inFlight--
      failures.push(`${window.location.pathname}: ${err.config?.method?.toUpperCase()} ${err.config?.url} -> ${err.response?.status ?? 'no response'} ${err.response?.data?.error ?? err.message}`)
      return Promise.reject(err)
    })
    render(
      <I18nProvider>
        <Bootstrap />
      </I18nProvider>,
    )
    const nav = await screen.findByRole('navigation', { name: /main navigation|navigasi utama/i }, { timeout: 10_000 })
    // The first sample site comes from the mock `GET /sites`.
    expect((await screen.findAllByText('Gudang Cikarang', {}, { timeout: 10_000 })).length).toBeGreaterThan(0)
    const links = within(nav).getAllByRole('link')
    expect(links.length).toBeGreaterThan(5)
    const headings: string[] = []
    for (const link of links) {
      fireEvent.click(link)
      expect(window.location.pathname).toBe(link.getAttribute('href'))
      // A lazy page keeps the previous one on screen until it has loaded: wait for a heading of its own.
      await waitFor(() => {
        const h1 = screen.getByRole('heading', { level: 1 }).textContent ?? ''
        expect(h1).not.toBe('')
        expect(headings).not.toContain(h1)
        headings.push(h1)
      }, { timeout: 10_000 })
      // Let this tab's requests settle, so a failure is caught and blamed on the right tab.
      await waitFor(() => expect(inFlight).toBe(0), { timeout: 10_000 })
    }
    expect(headings).toHaveLength(links.length)
    expect(failures).toEqual([])
  }, 60_000)
})
