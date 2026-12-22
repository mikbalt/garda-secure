import { describe, expect, it } from 'vitest'
import type { AttendanceRecord } from '../../types'
import { routes, w, type Body } from './core'
import './guards'

const put = (path: string, body: Body) => {
  const r = routes.find((x) => x.method === 'PUT' && x.re.test(path))!
  const m = r.re.exec(path)!
  return r.fn({ params: Object.fromEntries(r.keys.map((k, i) => [k, m[i + 1]])), query: {}, body })
}

// Like the API (D-170, TAQ-123): deactivating a guard ends their templates and drops their
// unattended shifts more than 24 hours out; the earlier ones keep the SOS of a running shift.
describe('demo mock: guard deactivation', () => {
  it('ends the templates and drops the shifts past the SOS bound', () => {
    const g = w.guards.find((x) => x.status === 'active' && w.templates.some((t) => t.guard_id === x.id && t.active))!
    const day = 86_400_000
    const at = (ms: number) => new Date(Date.now() + ms).toISOString()
    const shift = (id: string, ms: number) => w.shifts.push({ id, guard_id: g.id, site_id: g.site_id!, start_time: at(ms), end_time: at(ms + 3600_000), created_at: at(0) })
    shift('past', -2 * day)
    shift('soon', day / 2)
    shift('later', 5 * day)
    shift('attended', 5 * day + 7200_000)
    w.attendance.push({ id: 'a1', shift_id: 'attended', guard_id: g.id, site_id: g.site_id! } as AttendanceRecord)

    put(`/guards/${g.id}`, { name: g.name, site_id: g.site_id, status: 'inactive' })

    expect(w.templates.filter((t) => t.guard_id === g.id && t.active)).toEqual([])
    const left = w.shifts.filter((s) => s.guard_id === g.id)
    expect(left.filter((s) => Date.parse(s.start_time) > Date.now() + day).map((s) => s.id)).toEqual(['attended'])
    expect(left.map((s) => s.id)).toEqual(expect.arrayContaining(['past', 'soon']))
  })
})
