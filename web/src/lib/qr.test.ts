import { describe, expect, it } from 'vitest'
import { qrExpiry } from './qr'

describe('qrExpiry', () => {
  it('reads the signed window end of a time-bound code (D-072)', () => {
    expect(qrExpiry('SP2:6f1c2a8e-3b4d-4e5f-9a0b-1c2d3e4f5a6b:1798000801:1800592801:a8hCHTqrt4EzMAvTjWBCvQ')?.toISOString()).toBe('2027-01-22T04:40:01.000Z')
  })
  it('has none for windowless or plain codes', () => {
    expect(qrExpiry('SP1:6f1c2a8e-3b4d-4e5f-9a0b-1c2d3e4f5a6b:a8hCHTqrt4EzMAvTjWBCvQ')).toBeUndefined()
    expect(qrExpiry('SP-1E6F7A8B9C0D')).toBeUndefined()
  })
})
