import { describe, expect, it, vi } from 'vitest'
import { testResource } from '../../test/resourceCases'

vi.mock('../../keycloak', () => ({ login: vi.fn(), freshToken: async () => 'token' }))

const { default: apiClient } = await import('../client')
const { media, recordChain } = await import('./media')

describe('media keys', () => {
  it.each([
    [['media-url'], media.key],
    [['record-chain'], recordChain.key],
  ])('%j', (want, key) => expect(key).toStrictEqual(want))
})

describe('media requests', () => {
  testResource(apiClient, [
    {
      name: 'media.url',
      query: () => media.url('defects/d1.jpg'),
      key: ['media-url', 'defects/d1.jpg'],
      method: 'GET',
      url: '/media/url',
      params: { key: 'defects/d1.jpg' },
    },
    {
      name: 'recordChain.check',
      query: () => recordChain.check('/incidents/i1/chain', 'v2'),
      key: ['record-chain', '/incidents/i1/chain', 'v2'],
      method: 'GET',
      url: '/incidents/i1/chain',
      params: {},
    },
    {
      name: 'recordChain.check (no version)',
      query: () => recordChain.check('/patrol/scans/sc1/chain'),
      key: ['record-chain', '/patrol/scans/sc1/chain', undefined],
      method: 'GET',
      url: '/patrol/scans/sc1/chain',
      params: {},
    },
  ])
})

describe('media data options (O1)', () => {
  it('media.url refetches the pre-signed URL well before its 15 minutes run out', () => {
    expect(media.url('k')).toMatchObject({ staleTime: 10 * 60_000, gcTime: 10 * 60_000 })
  })
})
