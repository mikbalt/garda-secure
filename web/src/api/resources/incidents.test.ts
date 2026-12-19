import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'
import { testResource } from '../../test/resourceCases'
import type { FlagRow, SosAlert } from '../../types'

vi.mock('../../keycloak', () => ({ login: vi.fn(), freshToken: async () => 'token' }))

const { default: apiClient } = await import('../client')
const { audit, defects, flags, incidents, sos, visitors } = await import('./incidents')

// 2026-12-20 03:00 in Asia/Jakarta, still 2026-12-19 in UTC: incidents.recent must use the site's zone.
beforeAll(() => {
  vi.useFakeTimers({ toFake: ['Date'] })
  vi.setSystemTime(new Date('2026-12-19T20:00:00Z'))
})
afterAll(() => {
  vi.useRealTimers()
})

/** One page of an infinite query, as TanStack asks for it. */
function page(opts: { queryKey: readonly unknown[]; queryFn?: unknown }, pageParam: number) {
  return { queryKey: opts.queryKey, queryFn: () => (opts.queryFn as (c: { pageParam: number }) => Promise<unknown>)({ pageParam }) }
}

const alert = (id: string, firedMin: number, ack = false): SosAlert => ({
  id,
  guard_id: 'g',
  site_id: 's1',
  fired_at: new Date(Date.UTC(2026, 11, 19, 10, firedMin)).toISOString(),
  received_at: new Date(Date.UTC(2026, 11, 19, 10, firedMin)).toISOString(),
  acknowledged_at: ack ? '2026-12-19T11:00:00Z' : undefined,
  flags: [],
})

const incidentFilter = { from: '2026-12-01', to: '2026-12-07', type: 'theft', severity: '', status: 'open' }
const flagFilter = { site: 's1', guard: '', flag: 'late_sync', status: 'false' as const, from: '2026-03-01', to: '2026-03-05' }
const auditFilter = { from: '2026-03-01', to: '2026-03-05', actor: ' ann ', resource: 'sites' }
const flagRow: FlagRow = {
  kind: 'attendance',
  record_id: 'a1',
  flag: 'late_sync',
  site_id: 's1',
  site_name: 'Gate A',
  guard_id: 'g1',
  guard_name: 'Budi',
  event_at: '2026-03-10T01:00:00Z',
}

describe('incidents keys', () => {
  it.each([
    [['incidents'], incidents.key],
    [['incidents', 's1'], incidents.site('s1')],
    [['sos'], sos.key],
    [['sos', 's1'], sos.site('s1')],
    [['defects'], defects.key],
    [['defects', 's1'], defects.site('s1')],
    [['visitors'], visitors.key],
    [['visitors', 's1'], visitors.site('s1')],
    [['flags'], flags.key],
    [['audit'], audit.key],
  ])('%j', (want, key) => expect(key).toStrictEqual(want))

  it('infinite lists start at offset 0', () => {
    expect(incidents.paged('s1', incidentFilter).initialPageParam).toBe(0)
    expect(sos.history('s1').initialPageParam).toBe(0)
  })
})

describe('incidents requests', () => {
  testResource(apiClient, [
    {
      name: 'incidents.recent',
      query: () => incidents.recent('s1', 'Asia/Jakarta'),
      key: ['incidents', 's1', 'recent'],
      method: 'GET',
      url: '/incidents',
      params: { site_id: 's1', from: '2026-12-14', to: '2026-12-20' },
    },
    {
      name: 'incidents.paged (second page)',
      query: () => page(incidents.paged('s1', incidentFilter), 50),
      key: ['incidents', 's1', 'paged', incidentFilter],
      method: 'GET',
      url: '/incidents',
      params: { site_id: 's1', from: '2026-12-01', to: '2026-12-07', type: 'theft', status: 'open', limit: '50', offset: '50' },
      reply: { data: [{ id: 'i1' }, { id: 'i2' }], headers: { 'x-total-count': '120' } },
      result: { rows: [{ id: 'i1' }, { id: 'i2' }], total: 120, truncated: true, offset: 50 },
    },
    { name: 'incidents.byId', query: () => incidents.byId('i1'), key: ['incident', 'i1'], method: 'GET', url: '/incidents/i1', params: {} },
    { name: 'incidents.setStatus', call: () => incidents.setStatus('i1', 'resolved'), method: 'PUT', url: '/incidents/i1/status', body: { status: 'resolved' } },
    {
      name: 'incidents.amend',
      call: () => incidents.amend('i1', { changes: { location: 'Dock' }, reason: 'typo' }),
      method: 'POST',
      url: '/incidents/i1/amendments',
      body: { changes: { location: 'Dock' }, reason: 'typo' },
    },
    {
      name: 'sos.active (newest first, acknowledged dropped)',
      query: () => sos.active(),
      key: ['sos', 'active'],
      method: 'GET',
      url: '/sos/active',
      params: {},
      reply: { data: [alert('a', 1), alert('b', 5), alert('c', 3, true)] },
      result: [alert('b', 5), alert('a', 1)],
    },
    {
      name: 'sos.active ({rows} body)',
      query: () => sos.active(),
      key: ['sos', 'active'],
      method: 'GET',
      url: '/sos/active',
      params: {},
      reply: { data: { rows: [alert('a', 1)] } },
      result: [alert('a', 1)],
    },
    {
      name: 'sos.unack',
      query: () => sos.unack('s1'),
      key: ['sos', 's1', 'unack'],
      method: 'GET',
      url: '/sos',
      params: { site_id: 's1', unack_only: 'true' },
    },
    {
      name: 'sos.history (first page)',
      query: () => page(sos.history('s1'), 0),
      key: ['sos', 's1', 'history'],
      method: 'GET',
      url: '/sos',
      params: { site_id: 's1', limit: '200', offset: '0' },
      reply: { data: [{ id: 'a1' }], headers: { 'x-total-count': '1', 'x-truncated': 'true' } },
      result: { rows: [{ id: 'a1' }], total: 1, truncated: true, offset: 0 },
    },
    { name: 'sos.acknowledge', call: () => sos.acknowledge('a1'), method: 'POST', url: '/sos/a1/acknowledge' },
    {
      name: 'defects.board',
      query: () => defects.board('s1'),
      key: ['defects', 's1', 'board'],
      method: 'GET',
      url: '/defects',
      params: { site_id: 's1', limit: '1000' },
      reply: { data: [{ id: 'd1' }] },
      result: { rows: [{ id: 'd1' }], total: 1, truncated: false, offset: 0 },
    },
    {
      name: 'defects.setStatus',
      call: () => defects.setStatus('d1', 'in_progress'),
      method: 'PUT',
      url: '/defects/d1/status',
      body: { status: 'in_progress' },
    },
    {
      name: 'visitors.range',
      query: () => visitors.range('s1', '2026-12-01', '2026-12-07'),
      key: ['visitors', 's1', '2026-12-01', '2026-12-07'],
      method: 'GET',
      url: '/visitors',
      params: { site_id: 's1', from: '2026-12-01', to: '2026-12-07', limit: '1000' },
      reply: { data: [{ id: 'v1' }], headers: { 'x-total-count': '1' } },
      result: { rows: [{ id: 'v1' }], total: 1, truncated: false, offset: 0 },
    },
    { name: 'visitors.byId', query: () => visitors.byId('v1'), key: ['visitor-detail', 'v1'], method: 'GET', url: '/visitors/v1', params: {} },
    {
      name: 'flags.page',
      query: () => flags.page(flagFilter, 50, 'Asia/Jakarta'),
      key: ['flags', flagFilter, 50, 'Asia/Jakarta'],
      method: 'GET',
      url: '/flags',
      params: {
        site_id: 's1',
        flag: 'late_sync',
        reviewed: 'false',
        from: '2026-02-28T17:00:00Z',
        to: '2026-03-05T17:00:00Z',
        limit: '50',
        offset: '50',
      },
    },
    {
      name: 'flags.review (sends only the flag identity)',
      call: () => flags.review(flagRow),
      method: 'POST',
      url: '/flags/review',
      body: { kind: 'attendance', record_id: 'a1', flag: 'late_sync' },
    },
    {
      name: 'audit.page',
      query: () => audit.page(auditFilter, 0, 'Asia/Jakarta'),
      key: ['audit', auditFilter, 0, 'Asia/Jakarta'],
      method: 'GET',
      url: '/audit',
      params: { from: '2026-02-28T17:00:00Z', to: '2026-03-05T17:00:00Z', actor: 'ann', resource_type: 'sites', limit: '50', offset: '0' },
    },
  ])
})
