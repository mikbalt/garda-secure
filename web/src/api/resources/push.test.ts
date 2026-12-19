import { describe, expect, it, vi } from 'vitest'
import { testResource } from '../../test/resourceCases'

vi.mock('../../keycloak', () => ({ login: vi.fn(), freshToken: async () => 'token' }))

const { default: apiClient } = await import('../client')
const { pushApi } = await import('./push')

const rows = [{ id: 'p1', kind: 'webpush', endpoint: 'https://push.test/1', created_at: '2026-12-01T00:00:00Z' }]
const sub = { kind: 'webpush' as const, endpoint: 'https://push.test/1', keys: { p256dh: 'k', auth: 'a' }, label: 'Chrome' }

describe('push keys', () => {
  it.each([
    [['push'], pushApi.key],
    [['push', 'browser'], pushApi.browserKey],
    [['push', 'preferences', 'save'], pushApi.savePreferencesKey],
  ])('%j', (want, key) => expect(key).toStrictEqual(want))
})

describe('push requests', () => {
  testResource(apiClient, [
    { name: 'pushApi.config', query: () => pushApi.config(), key: ['push', 'config'], method: 'GET', url: '/push/config', params: {} },
    {
      name: 'pushApi.subscriptions',
      query: () => pushApi.subscriptions(),
      key: ['push', 'subscriptions'],
      method: 'GET',
      url: '/push/subscriptions',
      params: {},
      reply: { data: rows },
    },
    { name: 'pushApi.preferences', query: () => pushApi.preferences(), key: ['push', 'preferences'], method: 'GET', url: '/push/preferences', params: {} },
    { name: 'pushApi.list', call: () => pushApi.list(), method: 'GET', url: '/push/subscriptions', params: {}, reply: { data: rows } },
    // A body that is not a list reads as no subscriptions.
    { name: 'pushApi.list (not a list)', call: () => pushApi.list(), method: 'GET', url: '/push/subscriptions', params: {}, reply: { data: { rows } }, result: [] },
    { name: 'pushApi.create', call: () => pushApi.create(sub), method: 'POST', url: '/push/subscriptions', body: sub },
    { name: 'pushApi.remove', call: () => pushApi.remove('a/b'), method: 'DELETE', url: '/push/subscriptions/a%2Fb' },
    {
      name: 'pushApi.savePreferences',
      call: () => pushApi.savePreferences({ sos: true, incident_high: false }),
      method: 'PUT',
      url: '/push/preferences',
      body: { events: { sos: true, incident_high: false } },
    },
    { name: 'pushApi.test', call: () => pushApi.test('id'), method: 'POST', url: '/push/test', body: { lang: 'id' } },
  ])
})
