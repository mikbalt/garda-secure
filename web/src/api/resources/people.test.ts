import { describe, expect, it, vi } from 'vitest'
import { testResource } from '../../test/resourceCases'
import type { GuardInput, ShiftTemplateInput } from '../../types'

vi.mock('../../keycloak', () => ({ login: vi.fn(), freshToken: async () => 'token' }))

const { default: apiClient } = await import('../client')
const { attendanceDaily, attendanceHistory, attendanceReview, guards, shiftTemplates, shifts } = await import('./people')

const guard: GuardInput = { name: 'Budi', employee_id: 'E1', site_id: 's1', role: 'guard', status: 'active', keycloak_user_id: null, site_ids: ['s2'] }
const shift = { guard_id: 'g1', start_time: '2026-12-01T00:00:00Z', end_time: '2026-12-01T08:00:00Z' }
const template: ShiftTemplateInput = { guard_id: 'g1', start_time: '07:00', end_time: '15:00', weekdays: [1, 2], valid_from: '2026-12-01', valid_until: null, active: true }

describe('people keys', () => {
  it.each([
    [['guards'], guards.key],
    [['guards', 's1'], guards.site('s1')],
    [['shifts'], shifts.key],
    [['shifts', 's1'], shifts.site('s1')],
    [['shift-templates'], shiftTemplates.key],
    [['shift-templates', 's1'], shiftTemplates.site('s1')],
    [['attendance-daily'], attendanceDaily.key],
    [['attendance-daily', 's1'], attendanceDaily.site('s1')],
    [['attendance-review'], attendanceReview.key],
    [['attendance-review', 's1'], attendanceReview.site('s1')],
    [['attendance-history'], attendanceHistory.key],
  ])('%j', (want, key) => expect(key).toStrictEqual(want))
})

describe('people requests', () => {
  testResource(apiClient, [
    { name: 'guards.list(site)', query: () => guards.list('s1'), key: ['guards', 's1'], method: 'GET', url: '/guards', params: { site_id: 's1' } },
    { name: "guards.list('all')", query: () => guards.list('all'), key: ['guards', 'all'], method: 'GET', url: '/guards', params: {} },
    { name: 'guards.create', call: () => guards.create(guard), method: 'POST', url: '/guards', body: guard },
    { name: 'guards.update', call: () => guards.update('g1', guard), method: 'PUT', url: '/guards/g1', body: guard },
    { name: 'guards.setPin', call: () => guards.setPin('g1', '4821'), method: 'PUT', url: '/guards/g1/pin', body: { pin: '4821' } },
    {
      name: 'shifts.range',
      query: () => shifts.range('s1', '2026-12-01', '2026-12-07'),
      key: ['shifts', 's1', '2026-12-01', '2026-12-07'],
      method: 'GET',
      url: '/shifts',
      params: { site_id: 's1', from: '2026-12-01', to: '2026-12-07' },
    },
    { name: 'shifts.create', call: () => shifts.create({ ...shift, site_id: 's1' }), method: 'POST', url: '/shifts', body: { ...shift, site_id: 's1' } },
    { name: 'shifts.update', call: () => shifts.update('sh1', shift), method: 'PUT', url: '/shifts/sh1', body: shift },
    { name: 'shifts.remove', call: () => shifts.remove('sh1'), method: 'DELETE', url: '/shifts/sh1' },
    {
      name: 'shiftTemplates.list',
      query: () => shiftTemplates.list('s1'),
      key: ['shift-templates', 's1'],
      method: 'GET',
      url: '/shift-templates',
      params: { site_id: 's1' },
    },
    {
      name: 'shiftTemplates.create',
      call: () => shiftTemplates.create({ ...template, site_id: 's1' }),
      method: 'POST',
      url: '/shift-templates',
      body: { ...template, site_id: 's1' },
    },
    { name: 'shiftTemplates.update', call: () => shiftTemplates.update('t1', template), method: 'PUT', url: '/shift-templates/t1', body: template },
    { name: 'shiftTemplates.remove', call: () => shiftTemplates.remove('t1'), method: 'DELETE', url: '/shift-templates/t1' },
    {
      name: 'attendanceDaily.day',
      query: () => attendanceDaily.day('s1', '2026-12-01'),
      key: ['attendance-daily', 's1', '2026-12-01'],
      method: 'GET',
      url: '/attendance/daily',
      params: { site_id: 's1', date: '2026-12-01' },
    },
    {
      name: 'attendanceDaily.override',
      call: () => attendanceDaily.override('sh1', { status: 'late', reason: 'Traffic', clock_in_at: '2026-12-01T00:20:00Z' }),
      method: 'PUT',
      url: '/attendance/shifts/sh1/override',
      body: { status: 'late', reason: 'Traffic', clock_in_at: '2026-12-01T00:20:00Z' },
    },
    {
      name: 'attendanceReview.list',
      query: () => attendanceReview.list('s1'),
      key: ['attendance-review', 's1'],
      method: 'GET',
      url: '/attendance/review',
      params: { site_id: 's1' },
    },
    { name: 'attendanceReview.mark', call: () => attendanceReview.mark('a1', { note: 'ok' }), method: 'POST', url: '/attendance/a1/review', body: { note: 'ok' } },
    {
      name: 'attendanceHistory.of(record)',
      query: () => attendanceHistory.of({ attendance_id: 'a1', shift_id: 'sh1' }),
      key: ['attendance-history', 'attendance', 'a1'],
      method: 'GET',
      url: '/attendance/a1/history',
      params: {},
    },
    {
      name: 'attendanceHistory.of(shift without record)',
      query: () => attendanceHistory.of({ shift_id: 'sh1' }),
      key: ['attendance-history', 'shift', 'sh1'],
      method: 'GET',
      url: '/attendance/shifts/sh1/history',
      params: {},
    },
    {
      name: "attendanceHistory.of(attendance_id '')",
      query: () => attendanceHistory.of({ attendance_id: '', shift_id: 'sh1' }),
      key: ['attendance-history', 'shift', 'sh1'],
      method: 'GET',
      url: '/attendance/shifts/sh1/history',
      params: {},
    },
  ])
})
