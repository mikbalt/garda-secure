import { describe, expect, it, vi } from 'vitest'
import { testResource } from '../../test/resourceCases'

vi.mock('../../keycloak', () => ({ login: vi.fn(), freshToken: async () => 'token' }))

const { default: apiClient } = await import('../client')
const { deviceAccounts, devices, pairTokens } = await import('./devices')

describe('devices keys', () => {
  it.each([
    [['devices'], devices.key],
    [['device-accounts'], deviceAccounts.key],
    [['pair-tokens', 't1'], pairTokens.key('t1')],
  ])('%j', (want, key) => expect(key).toStrictEqual(want))
})

describe('devices requests', () => {
  testResource(apiClient, [
    { name: 'devices.list', query: () => devices.list(), key: ['devices'], method: 'GET', url: '/devices', params: {} },
    {
      name: 'devices.update',
      call: () => devices.update('d1', { name: 'Gate tablet', site_id: 's1', status: 'active' }),
      method: 'PUT',
      url: '/devices/d1',
      body: { name: 'Gate tablet', site_id: 's1', status: 'active' },
    },
    { name: 'devices.reset', call: () => devices.reset('d1'), method: 'POST', url: '/devices/d1/reset', body: {} },
    { name: 'deviceAccounts.list', query: () => deviceAccounts.list(), key: ['device-accounts'], method: 'GET', url: '/device-accounts', params: {} },
    { name: 'deviceAccounts.create', call: () => deviceAccounts.create('tab-1'), method: 'POST', url: '/device-accounts', body: { name: 'tab-1' } },
    { name: 'deviceAccounts.resetPassword', call: () => deviceAccounts.resetPassword('a1'), method: 'POST', url: '/device-accounts/a1/reset-password' },
    { name: 'pairTokens.issue', call: () => pairTokens.issue('s1'), method: 'POST', url: '/pair-tokens', body: { scope: 'site', site_id: 's1' } },
    { name: 'pairTokens.get', call: () => pairTokens.get('t1'), method: 'GET', url: '/pair-tokens/t1', params: {} },
    { name: 'pairTokens.approve', call: () => pairTokens.approve('t1'), method: 'POST', url: '/pair-tokens/t1/approve' },
    { name: 'pairTokens.deny', call: () => pairTokens.deny('t1'), method: 'POST', url: '/pair-tokens/t1/deny' },
    { name: 'pairTokens.cancel', call: () => pairTokens.cancel('t1'), method: 'DELETE', url: '/pair-tokens/t1' },
    { name: 'deviceAccounts.setEnabled', call: () => deviceAccounts.setEnabled('a1', false), method: 'PUT', url: '/device-accounts/a1', body: { enabled: false } },
  ])
})
