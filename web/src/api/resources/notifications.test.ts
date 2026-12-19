import { describe, expect, it, vi } from 'vitest'
import { testResource } from '../../test/resourceCases'
import type { ChannelSettings } from '../../types'

vi.mock('../../keycloak', () => ({ login: vi.fn(), freshToken: async () => 'token' }))

const { default: apiClient } = await import('../client')
const { channelSettings, notifications } = await import('./notifications')

const site = { siteId: 's1' }
const allSites = { siteId: '' }
const ops = { ops: true as const }
const rule = { event_type: 'sos', channel: 'whatsapp', recipient: '628123456789' }
const current: ChannelSettings = {
  smtp: { host: 'smtp.test', port: '587', user: 'u', password: '********', from: 'ops@garda.test' },
  whatsapp: { api_url: '', token: '', phone_number_id: '', template_name: '', template_lang: '' },
}

describe('notifications keys', () => {
  it.each([
    [['channels'], channelSettings.key],
    [['notification-log'], notifications.logKey(site)],
    [['notification-log'], notifications.logKey(allSites)],
    [['ops-log'], notifications.logKey(ops)],
  ])('%j', (want, key) => expect(key).toStrictEqual(want))

  it('event types never go stale (O1)', () => {
    expect(notifications.eventTypes(site).staleTime).toBe(Infinity)
    expect(notifications.eventTypes(ops).staleTime).toBe(Infinity)
  })
})

describe('notifications requests', () => {
  testResource(apiClient, [
    {
      name: 'notifications.rules (site)',
      query: () => notifications.rules(site),
      key: ['rules', 's1'],
      method: 'GET',
      url: '/notifications/rules',
      params: { site_id: 's1' },
    },
    { name: 'notifications.rules (ops)', query: () => notifications.rules(ops), key: ['ops-rules'], method: 'GET', url: '/notifications/ops-rules', params: {} },
    {
      name: 'notifications.addRule (site)',
      call: () => notifications.addRule(site, rule),
      method: 'POST',
      url: '/notifications/rules',
      body: { site_id: 's1', ...rule },
    },
    { name: 'notifications.addRule (ops)', call: () => notifications.addRule(ops, rule), method: 'POST', url: '/notifications/ops-rules', body: rule },
    {
      name: 'notifications.setRuleEnabled (site)',
      call: () => notifications.setRuleEnabled(site, 'r1', false),
      method: 'PUT',
      url: '/notifications/rules/r1',
      body: { enabled: false },
    },
    {
      name: 'notifications.setRuleEnabled (ops)',
      call: () => notifications.setRuleEnabled(ops, 'o1', true),
      method: 'PUT',
      url: '/notifications/ops-rules/o1',
      body: { enabled: true },
    },
    { name: 'notifications.deleteRule (site)', call: () => notifications.deleteRule(site, 'r1'), method: 'DELETE', url: '/notifications/rules/r1' },
    { name: 'notifications.deleteRule (ops)', call: () => notifications.deleteRule(ops, 'o1'), method: 'DELETE', url: '/notifications/ops-rules/o1' },
    {
      name: 'notifications.eventTypes (site)',
      query: () => notifications.eventTypes(site),
      key: ['event-types'],
      method: 'GET',
      url: '/notifications/event-types',
      params: {},
    },
    {
      name: 'notifications.eventTypes (ops)',
      query: () => notifications.eventTypes(ops),
      key: ['ops-event-types'],
      method: 'GET',
      url: '/notifications/ops-event-types',
      params: {},
    },
    {
      name: 'notifications.channels',
      query: () => notifications.channels(),
      key: ['notification-channels'],
      method: 'GET',
      url: '/notifications/channels',
      params: {},
    },
    {
      name: 'notifications.log (site)',
      query: () => notifications.log(site),
      key: ['notification-log', 's1'],
      method: 'GET',
      url: '/notifications/log',
      params: { site_id: 's1', limit: '200' },
    },
    // '' = every site: the key keeps the empty filter, the request drops it.
    {
      name: 'notifications.log (all sites)',
      query: () => notifications.log(allSites),
      key: ['notification-log', ''],
      method: 'GET',
      url: '/notifications/log',
      params: { limit: '200' },
    },
    { name: 'notifications.log (ops)', query: () => notifications.log(ops), key: ['ops-log'], method: 'GET', url: '/notifications/ops-log', params: { limit: '200' } },
    {
      name: 'notifications.failed (realm)',
      query: () => notifications.failed(false),
      key: ['notification-log', 'failed-count'],
      method: 'GET',
      url: '/notifications/log',
      params: { status: 'failed', limit: '200' },
    },
    {
      name: 'notifications.failed (ops)',
      query: () => notifications.failed(true),
      key: ['ops-log', 'failed-count'],
      method: 'GET',
      url: '/notifications/ops-log',
      params: { status: 'failed', limit: '200' },
    },
    { name: 'notifications.retry (site)', call: () => notifications.retry(site, 'l1'), method: 'POST', url: '/notifications/log/l1/retry' },
    { name: 'notifications.retry (ops)', call: () => notifications.retry(ops, 'l1'), method: 'POST', url: '/notifications/ops-log/l1/retry' },
    { name: 'channelSettings.get', query: () => channelSettings.get(), key: ['channels'], method: 'GET', url: '/settings/channels', params: {} },
    {
      name: 'channelSettings.save',
      call: () => channelSettings.save(current, 'whatsapp', { api_url: 'https://wa.test', token: 't' }),
      method: 'PUT',
      url: '/settings/channels',
      body: { smtp: current.smtp, whatsapp: { api_url: 'https://wa.test', token: 't' } },
    },
    {
      name: 'channelSettings.test',
      call: () => channelSettings.test('email', 'ops@garda.test'),
      method: 'POST',
      url: '/settings/channels/test',
      body: { channel: 'email', recipient: 'ops@garda.test' },
    },
  ])
})
