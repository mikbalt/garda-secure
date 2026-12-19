import { describe, expect, it, vi } from 'vitest'
import { testResource } from '../../test/resourceCases'

vi.mock('../../keycloak', () => ({ login: vi.fn(), freshToken: async () => 'token' }))

const { default: apiClient } = await import('../client')
const { clients } = await import('./clients')

const form = new FormData()
form.append('name', 'Acme')

describe('clients keys', () => {
  it('root', () => expect(clients.key).toStrictEqual(['clients']))
})

describe('clients requests', () => {
  testResource(apiClient, [
    { name: 'clients.list', query: () => clients.list(), key: ['clients'], method: 'GET', url: '/clients', params: {} },
    {
      name: 'clients.create',
      call: () => clients.create({ name: 'Acme', home_realm: 'acme' }),
      method: 'POST',
      url: '/clients',
      body: { name: 'Acme', home_realm: 'acme' },
    },
    { name: 'clients.update', call: () => clients.update('c1', { name: 'Acme' }), method: 'PUT', url: '/clients/c1', body: { name: 'Acme' } },
    { name: 'clients.setActive(true)', call: () => clients.setActive('c1', true), method: 'PATCH', url: '/clients/c1/activate' },
    { name: 'clients.setActive(false)', call: () => clients.setActive('c1', false), method: 'PATCH', url: '/clients/c1/deactivate' },
    { name: 'clients.setBrand', call: () => clients.setBrand('c1', form), method: 'PUT', url: '/clients/c1/brand', body: [['name', 'Acme']] },
  ])
})
