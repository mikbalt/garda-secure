import { describe, expect, it, vi } from 'vitest'
import { testResource } from '../../test/resourceCases'

vi.mock('../../keycloak', () => ({ login: vi.fn(), freshToken: async () => 'token' }))

const { default: apiClient } = await import('../client')
const { backups, system } = await import('./system')

describe('system keys', () => {
  it.each([
    [['backups'], backups.key],
    [['system-status'], system.key],
  ])('%j', (want, key) => expect(key).toStrictEqual(want))
})

describe('system requests', () => {
  testResource(apiClient, [
    { name: 'backups.list', query: () => backups.list(), key: ['backups'], method: 'GET', url: '/backups', params: {} },
    { name: 'backups.create', call: () => backups.create(), method: 'POST', url: '/backups' },
    { name: 'system.status', query: () => system.status(), key: ['system-status'], method: 'GET', url: '/system/status', params: {} },
    { name: 'system.planUpdate', call: () => system.planUpdate('v1.2.0'), method: 'POST', url: '/system/update/plan', body: { target: 'v1.2.0' } },
    { name: 'system.applyUpdate', call: () => system.applyUpdate('r1'), method: 'POST', url: '/system/update/apply', body: { request_id: 'r1' } },
  ])
})
