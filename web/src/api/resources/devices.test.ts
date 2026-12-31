import { describe, expect, it, vi } from 'vitest'
import { testResource } from '../../test/resourceCases'

vi.mock('../../keycloak', () => ({ login: vi.fn(), freshToken: async () => 'token' }))

const { default: apiClient } = await import('../client')
const { devices, pairTokens } = await import('./devices')

describe('devices keys', () => {
  it.each([
    [['devices'], devices.key],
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
    { name: 'pairTokens.issue', call: () => pairTokens.issue('s1'), method: 'POST', url: '/pair-tokens', body: { scope: 'site', site_id: 's1' } },
    { name: 'pairTokens.get', call: () => pairTokens.get('t1'), method: 'GET', url: '/pair-tokens/t1', params: {} },
    { name: 'pairTokens.approve', call: () => pairTokens.approve('t1'), method: 'POST', url: '/pair-tokens/t1/approve' },
    { name: 'pairTokens.deny', call: () => pairTokens.deny('t1'), method: 'POST', url: '/pair-tokens/t1/deny' },
    { name: 'pairTokens.cancel', call: () => pairTokens.cancel('t1'), method: 'DELETE', url: '/pair-tokens/t1' },
  ])
})
