import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { I18nProvider } from '../i18n/I18nProvider'
import { getGuardToken, setGuardToken } from '../api/resources/phone'
import { Jaga } from './JagaApp'
import { writePaired } from './store'

// bcrypt of "4826" made by the API's Go bcrypt.
const GO_HASH = '$2a$04$UslP1mofaRZ4iOsUsVmhKuskMoIju1EW8jUrr5UqL6InGfHGflwKG'

/** No signal for writes; reads come from the service worker's copy (sw.ts). */
function offline() {
  vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
    if (init?.method === 'GET' && url.endsWith('/device/roster'))
      return new Response(JSON.stringify({ guards: [{ id: 'g1', name: 'Budi', pin_hash: GO_HASH }] }), { status: 200 })
    if (init?.method === 'GET' && url.endsWith('/device/routes')) return new Response('[]', { status: 200 })
    throw new TypeError('Failed to fetch')
  })
}

async function enterPin(pin: string) {
  render(
    <I18nProvider>
      <Jaga />
    </I18nProvider>
  )
  fireEvent.change(screen.getByLabelText('PIN'), { target: { value: pin } })
  fireEvent.click(screen.getByRole('button', { name: 'Buka' }))
}

describe('offline PIN gate (D-196)', () => {
  it('opens with the right PIN against the guard’s own hash, without a guard token (guard_unverified)', async () => {
    writePaired({ guard: { id: 'g1', name: 'Budi' }, site: { id: 's1', name: 'Pos', time_zone: 'Asia/Jakarta' } })
    setGuardToken('stale')
    offline()
    await enterPin('4826')
    expect(await screen.findByRole('button', { name: 'Kunci' })).toBeInTheDocument()
    expect(getGuardToken()).toBe('')
  })

  it('stays locked with a wrong PIN', async () => {
    writePaired({ guard: { id: 'g1', name: 'Budi' }, site: { id: 's1', name: 'Pos', time_zone: 'Asia/Jakarta' } })
    offline()
    await enterPin('0000')
    expect(await screen.findByText('PIN salah.')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Kunci' })).not.toBeInTheDocument()
  })
})
