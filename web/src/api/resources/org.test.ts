import { describe, expect, it, vi } from 'vitest'
import { testResource } from '../../test/resourceCases'
import type { SiteInput, UserCreateInput } from '../../types'

vi.mock('../../keycloak', () => ({ login: vi.fn(), freshToken: async () => 'token' }))

const { default: apiClient } = await import('../client')
const { dashboard, dashboardSites, me, sites, users } = await import('./org')

const site: SiteInput = { name: 'HQ', client_org_id: 'c1', timezone: 'Asia/Jakarta', config_json: {} as SiteInput['config_json'] }
const user: UserCreateInput = { username: 'ann', roles: ['hr'], sites: ['s1'], send_invite: true }

describe('org keys', () => {
  it.each([
    [['sites'], sites.key],
    [['me'], me.key],
    [['users'], users.key],
    [['dashboard'], dashboard.key],
    [['dashboard', 's1'], dashboard.site('s1')],
    [['dashboard-sites'], dashboardSites.key],
  ])('%j', (want, key) => expect(key).toStrictEqual(want))
})

describe('org requests', () => {
  testResource(apiClient, [
    { name: 'sites.list', query: () => sites.list(), key: ['sites'], method: 'GET', url: '/sites', params: {} },
    {
      name: 'sites.withInactive',
      query: () => sites.withInactive(),
      key: ['sites', 'all'],
      method: 'GET',
      url: '/sites',
      params: { include_inactive: 'true' },
    },
    { name: 'sites.create', call: () => sites.create(site), method: 'POST', url: '/sites', body: site },
    { name: 'sites.update', call: () => sites.update('s1', site), method: 'PUT', url: '/sites/s1', body: site },
    { name: 'sites.setActive(true)', call: () => sites.setActive('s1', true), method: 'PATCH', url: '/sites/s1/activate' },
    { name: 'sites.setActive(false)', call: () => sites.setActive('s1', false), method: 'PATCH', url: '/sites/s1/deactivate' },
    { name: 'sites.setClient', call: () => sites.setClient('s1', 'c2'), method: 'PUT', url: '/sites/s1/client', body: { client_org_id: 'c2' } },
    { name: 'me.get', query: () => me.get(), key: ['me'], method: 'GET', url: '/me', params: {} },
    {
      name: 'users.list (filtered)',
      query: () => users.list({ q: 'ann', role: 'hr', status: 'enabled', first: 25 }, 25),
      key: ['users', { q: 'ann', role: 'hr', status: 'enabled', first: 25, max: 25 }],
      method: 'GET',
      url: '/users',
      params: { search: 'ann', role: 'hr', enabled: 'true', first: 25, max: 25 },
      reply: { data: [{ id: 'u1' }], headers: { 'x-total-count': '40' } },
      result: { rows: [{ id: 'u1' }], total: 40 },
    },
    {
      name: 'users.list (unfiltered, no total header)',
      query: () => users.list({ q: '', role: '', status: 'all', first: 0 }, 25),
      key: ['users', { q: '', role: '', status: 'all', first: 0, max: 25 }],
      method: 'GET',
      url: '/users',
      params: { first: 0, max: 25 },
      reply: { data: [{ id: 'u1' }, { id: 'u2' }] },
      result: { rows: [{ id: 'u1' }, { id: 'u2' }], total: 2 },
    },
    { name: 'users.create', call: () => users.create(user), method: 'POST', url: '/users', body: user },
    { name: 'users.update', call: () => users.update('u1', { enabled: false }), method: 'PUT', url: '/users/u1', body: { enabled: false } },
    {
      name: 'users.resetPassword',
      call: () => users.resetPassword('u1', { send_email: true }),
      method: 'POST',
      url: '/users/u1/reset-password',
      body: { send_email: true },
    },
    { name: 'users.resetOtp', call: () => users.resetOtp('u1'), method: 'POST', url: '/users/u1/reset-otp' },
    { name: 'users.logout', call: () => users.logout('u1'), method: 'POST', url: '/users/u1/logout' },
    {
      name: 'dashboard.summary',
      query: () => dashboard.summary('s1'),
      key: ['dashboard', 's1'],
      method: 'GET',
      url: '/dashboard/summary',
      params: { site_id: 's1' },
    },
    { name: 'dashboardSites.list', query: () => dashboardSites.list(), key: ['dashboard-sites'], method: 'GET', url: '/dashboard/sites', params: {} },
  ])
})
