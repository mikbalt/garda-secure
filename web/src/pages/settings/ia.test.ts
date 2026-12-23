import { describe, expect, it } from 'vitest'
import { legacySettingsUrl } from './ia'

describe('old /settings?tab= links (D-192)', () => {
  it.each([
    ['sites', '/settings/locations/sites'],
    ['devices', '/settings/locations/devices'],
    ['rules', '/settings/alerts/rules'],
    ['log', '/settings/alerts/log'],
    ['channels', '/settings/alerts/channels'],
    ['clients', '/settings/company/clients'],
    ['system', '/settings/system/status'],
    ['backups', '/settings/system/backups'],
    ['ops', '/settings/system/ops'],
    ['opslog', '/settings/system/opslog'],
    ['platform', '/settings/system/platform'],
  ])('?tab=%s goes to %s', (tab, url) => {
    expect(legacySettingsUrl(`?tab=${tab}`)).toBe(url)
  })

  it('keeps the other query parameters', () => {
    expect(legacySettingsUrl('?tab=rules&new=1')).toBe('/settings/alerts/rules?new=1')
    expect(legacySettingsUrl('?site=s1&tab=sites&new=1')).toBe('/settings/locations/sites?site=s1&new=1')
  })

  it('sends a removed or unknown tab to the settings start page', () => {
    expect(legacySettingsUrl('?tab=payroll')).toBe('/settings')
    expect(legacySettingsUrl('?tab=constructor&new=1')).toBe('/settings?new=1')
  })

  it('leaves a URL without ?tab= alone', () => {
    expect(legacySettingsUrl('')).toBeNull()
    expect(legacySettingsUrl('?new=1')).toBeNull()
  })
})
