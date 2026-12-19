import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { I18nProvider } from '../../i18n/I18nProvider'
import { Bootstrap } from '../../bootstrap/Bootstrap'

vi.mock('../../config', () => ({
  config: { apiUrl: '/api/v1', keycloakUrl: '/auth', keycloakClientId: 'securepatrol-web', realms: [], demo: true, demoRefused: false, idleLogoutMinutes: 0 },
}))

// The demo app boots on the in-browser mock API and every page in the main menu renders (admin, the demo default role).
describe('demo app', () => {
  it('boots on the sample data and renders every tab of the main menu', async () => {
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
    }
    expect(headings).toHaveLength(links.length)
  }, 60_000)
})
