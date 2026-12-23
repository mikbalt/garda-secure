import { describe, expect, it } from 'vitest'
import { parseCode } from './code'
import { deviceLabel } from './store'

describe('parseCode (D-194)', () => {
  it('normalises case, dashes and look-alike letters', () => {
    expect(parseCode('abcde-fghjk')).toBe('ABCDE-FGHJK')
    expect(parseCode('0OIL1 23456')).toBe('00111-23456')
  })
  it('refuses anything else', () => {
    for (const bad of ['', 'ABCDE', 'ABCDE-FGHJKX', 'ABCDU-FGHJK', '<script>', 'ABCDE/FGHJK']) expect(parseCode(bad)).toBe('')
  })
})

describe('deviceLabel', () => {
  it('names the browser and Android version', () => {
    expect(deviceLabel('Mozilla/5.0 (Linux; Android 14; SM-A145F) AppleWebKit/537.36 Chrome/131.0 Mobile Safari/537.36')).toBe('Chrome, Android 14')
    expect(deviceLabel('Mozilla/5.0 (Linux; Android 13) SamsungBrowser/26.0 Chrome/122.0 Mobile Safari/537.36')).toBe('Samsung Internet, Android 13')
    expect(deviceLabel('curl/8')).toBe('Browser')
  })
})
