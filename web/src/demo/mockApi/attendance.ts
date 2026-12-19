/**
 * Demo API: daily attendance, review and overrides (F6).
 */
import { iso, uid, wib } from '../world'
import { bad, byId, dayRange, guardName, now, on, siteOf, w } from './core'
import { dailyRows } from './domain'

on('GET', '/attendance/daily', ({ query }) => ({ site_id: query.site_id, date: query.date ?? iso(wib(0, 0)).slice(0, 10), rows: dailyRows(siteOf(query).id, dayRange(query.date)) }))
on('GET', '/attendance/review', ({ query }) => w.attendance.filter((a) => a.site_id === query.site_id && a.needs_review).map((a) => ({ ...a, guard_name: guardName(a.guard_id) })))
on('POST', '/attendance/:id/review', ({ params, body }) =>
  Object.assign(byId(w.attendance, params.id), { needs_review: false, reviewed_by: 'demo', reviewed_at: iso(now()), review_note: body.note ?? undefined }),
)
on('PUT', '/attendance/shifts/:shiftId/override', ({ params, body }) => {
  if (!String(body.reason ?? '').trim()) throw bad('reason_required', 'a reason is required for an attendance override')
  const shift = byId(w.shifts, params.shiftId)
  let a = w.attendance.find((x) => x.shift_id === shift.id)
  if (!a) {
    a = { id: uid(), shift_id: shift.id, guard_id: shift.guard_id, site_id: shift.site_id, status: 'present', late_minutes: 0, early_out_minutes: 0, needs_review: false, created_at: iso(now()), flags: [] }
    w.attendance.push(a)
  }
  const before = { ...a }
  const fresh = !w.attendance.some((x) => x.id === a!.id && x.overridden_at) && !before.clock_in_at && !before.override_reason
  const out = Object.assign(a, { status: body.status, override_reason: body.reason, overridden_by: 'demo/admin', overridden_at: iso(now()), needs_review: false, clock_in_at: body.clock_in_at ?? a.clock_in_at, clock_out_at: body.clock_out_at ?? a.clock_out_at })
  ;(w.attendance_overrides ??= []).push({
    id: uid(), attendance_id: a.id, shift_id: shift.id, site_id: shift.site_id,
    before_status: fresh ? undefined : before.status, before_clock_in_at: before.clock_in_at, before_clock_out_at: before.clock_out_at, before_reason: before.override_reason,
    after_status: out.status, after_clock_in_at: out.clock_in_at, after_clock_out_at: out.clock_out_at,
    reason: String(body.reason), actor: 'demo/admin', created_at: iso(now()),
  })
  return out
})
on('GET', '/attendance/:id/history', ({ params }) => {
  const a = byId(w.attendance, params.id)
  return { attendance: a, overrides: (w.attendance_overrides ?? []).filter((o) => o.attendance_id === a.id) }
})
on('GET', '/attendance/shifts/:shiftId/history', ({ params }) => {
  const a = w.attendance.find((x) => x.shift_id === params.shiftId)
  return { attendance: a ?? null, overrides: a ? (w.attendance_overrides ?? []).filter((o) => o.attendance_id === a.id) : [] }
})
