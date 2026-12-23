import { describe, expect, it } from 'vitest'
import { offlinePinOk } from './pin'

// bcrypt of "4826" made by the API's Go bcrypt (the roster's pin_hash format).
const GO_HASH = '$2a$04$UslP1mofaRZ4iOsUsVmhKuskMoIju1EW8jUrr5UqL6InGfHGflwKG'

describe('offline PIN check (D-196)', () => {
  it('accepts the PIN against the guard’s own bcrypt hash', async () => {
    expect(await offlinePinOk(GO_HASH, '4826')).toBe(true)
  })
  it('rejects a wrong PIN, an empty PIN and a missing or broken hash', async () => {
    expect(await offlinePinOk(GO_HASH, '0000')).toBe(false)
    expect(await offlinePinOk(GO_HASH, '')).toBe(false)
    expect(await offlinePinOk(null, '4826')).toBe(false)
    expect(await offlinePinOk('not-a-hash', '4826')).toBe(false)
  })
})
