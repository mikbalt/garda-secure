import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'
import { testResource } from '../../test/resourceCases'
import type { RouteInput, RouteSchedule } from '../../types'

vi.mock('../../keycloak', () => ({ login: vi.fn(), freshToken: async () => 'token' }))

const { default: apiClient } = await import('../client')
const { floorplans, patrolLive, patrolRoutes, patrolSessions, routeSchedules } = await import('./patrol')

const route: RouteInput = { name: 'Perimeter', active: true, checkpoints: [{ name: 'Gate', order_index: 0, sla_minutes: 10 }] }
const schedule: RouteSchedule = { weekdays: [1, 2], start_time: '22:00', end_time: '06:00', every_minutes: 120, grace_minutes: 15, active: true }
const form = new FormData()
form.append('name', 'Lobby')

// 2026-12-20 03:00 in Asia/Jakarta, still 2026-12-19 in UTC: patrolSessions.recent must use the site's zone.
beforeAll(() => {
  vi.useFakeTimers({ toFake: ['Date'] })
  vi.setSystemTime(new Date('2026-12-19T20:00:00Z'))
})
afterAll(() => {
  vi.useRealTimers()
})

describe('patrol keys', () => {
  it.each([
    [['patrol-routes'], patrolRoutes.key],
    [['patrol-routes', 's1'], patrolRoutes.site('s1')],
    [['route-schedules'], routeSchedules.key],
    [['patrol-live'], patrolLive.key],
    [['patrol-live', 's1'], patrolLive.site('s1')],
    [['patrol-sessions'], patrolSessions.key],
    [['patrol-sessions', 's1'], patrolSessions.site('s1')],
    [['floorplans'], floorplans.key],
    [['floorplans', 's1'], floorplans.site('s1')],
  ])('%j', (want, key) => expect(key).toStrictEqual(want))
})

describe('patrol requests', () => {
  testResource(apiClient, [
    {
      name: 'patrolRoutes.list',
      query: () => patrolRoutes.list('s1'),
      key: ['patrol-routes', 's1'],
      method: 'GET',
      url: '/patrol/routes',
      params: { site_id: 's1' },
    },
    { name: 'patrolRoutes.create', call: () => patrolRoutes.create({ ...route, site_id: 's1' }), method: 'POST', url: '/patrol/routes', body: { ...route, site_id: 's1' } },
    { name: 'patrolRoutes.update', call: () => patrolRoutes.update('r1', route), method: 'PUT', url: '/patrol/routes/r1', body: route },
    { name: 'patrolRoutes.regenerateQr', call: () => patrolRoutes.regenerateQr('r1'), method: 'POST', url: '/patrol/routes/r1/regenerate-qr' },
    { name: 'routeSchedules.of', query: () => routeSchedules.of('r1'), key: ['route-schedules', 'r1'], method: 'GET', url: '/patrol/routes/r1/schedules', params: {} },
    {
      name: 'routeSchedules.replace',
      call: () => routeSchedules.replace('r1', [schedule]),
      method: 'PUT',
      url: '/patrol/routes/r1/schedules',
      body: { schedules: [schedule] },
    },
    { name: 'patrolLive.list', query: () => patrolLive.list('s1'), key: ['patrol-live', 's1'], method: 'GET', url: '/patrol/live', params: { site_id: 's1' } },
    { name: 'patrolLive.ticket', call: () => patrolLive.ticket('s1'), method: 'POST', url: '/ws/ticket', body: { site_id: 's1' } },
    {
      name: 'patrolSessions.range',
      query: () => patrolSessions.range('s1', '2026-12-01', '2026-12-07'),
      key: ['patrol-sessions', 's1', '2026-12-01', '2026-12-07'],
      method: 'GET',
      url: '/patrol/sessions',
      params: { site_id: 's1', from: '2026-12-01', to: '2026-12-07' },
    },
    {
      name: 'patrolSessions.recent',
      query: () => patrolSessions.recent('s1', 'Asia/Jakarta'),
      key: ['patrol-sessions', 's1', 'onboarding'],
      method: 'GET',
      url: '/patrol/sessions',
      params: { site_id: 's1', from: '2026-10-21', to: '2026-12-20' },
    },
    { name: 'patrolSessions.byId', query: () => patrolSessions.byId('p1'), key: ['patrol-session', 'p1'], method: 'GET', url: '/patrol/sessions/p1', params: {} },
    {
      name: 'floorplans.list',
      query: () => floorplans.list('s1'),
      key: ['floorplans', 's1'],
      method: 'GET',
      url: '/sites/s1/floorplans',
      params: {},
    },
    { name: 'floorplans.upload', call: () => floorplans.upload('s1', form), method: 'POST', url: '/sites/s1/floorplans', body: [['name', 'Lobby']] },
    { name: 'floorplans.remove', call: () => floorplans.remove('s1', 'f1'), method: 'DELETE', url: '/sites/s1/floorplans/f1' },
  ])
})

describe('patrol data options (O1)', () => {
  it('floorplans.list refreshes pre-signed image URLs before they expire', () => {
    expect(floorplans.list('s1')).toMatchObject({ staleTime: 5 * 60_000, refetchInterval: 10 * 60_000 })
  })
})
