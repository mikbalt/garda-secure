/**
 * Demo API: shift templates and shifts.
 */
import { iso, uid, wib, type DemoWorld } from '../world'
import { HttpError, byId, dateRange, inRange, now, on, w } from './core'

on('GET', '/shift-templates', ({ query }) =>
  w.templates.filter((t) => t.site_id === query.site_id).map((t) => ({ ...t, skipped_days: skippedDays(t) })),
)
on('POST', '/shift-templates', ({ body }) => {
  const t = { id: uid(), active: true, created_at: iso(now()), updated_at: iso(now()), ...body } as DemoWorld['templates'][0]
  assertNoClash(t)
  w.templates.push(t)
  return { template: t, ...generate(t) }
})
on('PUT', '/shift-templates/:id', ({ params, body }) => {
  assertNoClash({ ...byId(w.templates, params.id), ...(body as Partial<DemoWorld['templates'][0]>) })
  const t = Object.assign(byId(w.templates, params.id), body, { updated_at: iso(now()) })
  w.shifts = w.shifts.filter((s) => !(s.template_id === t.id && Date.parse(s.start_time) > Date.now() && !w.attendance.some((a) => a.shift_id === s.id)))
  return { template: t, ...generate(t) }
})
on('DELETE', '/shift-templates/:id', ({ params }) => {
  w.templates = w.templates.filter((t) => t.id !== params.id)
  w.shifts = w.shifts.filter((s) => !(s.template_id === params.id && Date.parse(s.start_time) > Date.now()))
  return null
})
/** The occurrences of a template in the next two weeks (demo sites are WIB). */
function occurrences(t: DemoWorld['templates'][0]): [Date, Date][] {
  if (!t.active) return []
  const [sh, sm] = t.start_time.split(':').map(Number)
  const [eh, em] = t.end_time.split(':').map(Number)
  const out: [Date, Date][] = []
  for (let day = 0; day <= 14; day++) {
    const start = wib(day, sh, sm)
    if (start.getTime() <= Date.now()) continue
    const wd = ((new Date(start.getTime() + 7 * 3600_000).getUTCDay() + 6) % 7) + 1
    if (!(t.weekdays ?? []).includes(wd)) continue
    out.push([start, eh * 60 + em <= sh * 60 + sm ? wib(day + 1, eh, em) : wib(day, eh, em)])
  }
  return out
}
const overlaps = (start: number, end: number, from: string, to: string) => start < Date.parse(to) && Date.parse(from) < end
function assertNoClash(t: DemoWorld['templates'][0]) {
  const mine = occurrences(t)
  const clash = w.templates.some(
    (o) => o.id !== t.id && o.guard_id === t.guard_id && occurrences(o).some(([from, to]) => mine.some(([a, b]) => overlaps(a.getTime(), b.getTime(), iso(from), iso(to)))),
  )
  if (clash) throw new HttpError(409, 'shift_overlap', 'the guard already has a shift at that time')
}
function assertFree(s: { id?: string; guard_id: string; start_time: string; end_time: string }) {
  const busy = w.shifts.some((o) => o.id !== s.id && o.guard_id === s.guard_id && overlaps(Date.parse(s.start_time), Date.parse(s.end_time), o.start_time, o.end_time))
  if (busy) throw new HttpError(409, 'shift_overlap', 'the guard already has a shift at that time')
}
/** Dates a template gets no shift because the guard has another one then. */
function skippedDays(t: DemoWorld['templates'][0]): string[] {
  return occurrences(t)
    .filter(([start, end]) => !w.shifts.some((s) => s.template_id === t.id && s.start_time === iso(start)) && w.shifts.some((s) => s.template_id !== t.id && s.guard_id === t.guard_id && overlaps(start.getTime(), end.getTime(), s.start_time, s.end_time)))
    .map(([start]) => new Date(start.getTime() + 7 * 3600_000).toISOString().slice(0, 10))
}
function generate(t: DemoWorld['templates'][0]): { generated_shifts: number; skipped_shifts: number } {
  const res = { generated_shifts: 0, skipped_shifts: 0 }
  for (const [start, end] of occurrences(t)) {
    if (w.shifts.some((s) => s.template_id === t.id && s.start_time === iso(start))) continue
    if (w.shifts.some((s) => s.guard_id === t.guard_id && overlaps(start.getTime(), end.getTime(), s.start_time, s.end_time))) {
      res.skipped_shifts++
      continue
    }
    w.shifts.push({ id: uid(), guard_id: t.guard_id, site_id: t.site_id, template_id: t.id, start_time: iso(start), end_time: iso(end), created_at: iso(now()) })
    res.generated_shifts++
  }
  return res
}
on('GET', '/shifts', ({ query }) =>
  w.shifts
    .filter((s) => s.site_id === query.site_id && inRange(s.start_time, dateRange(query.from, query.to)) && (!query.guard_id || s.guard_id === query.guard_id))
    .sort((a, b) => a.start_time.localeCompare(b.start_time)),
)
on('POST', '/shifts', ({ body }) => {
  const s = { id: uid(), created_at: iso(now()), ...body } as DemoWorld['shifts'][0]
  assertFree(s)
  w.shifts.push(s)
  return s
})
on('PUT', '/shifts/:id', ({ params, body }) => {
  if (w.attendance.some((a) => a.shift_id === params.id)) throw new HttpError(409, 'shift_has_attendance', 'shift already has attendance')
  assertFree({ ...byId(w.shifts, params.id), ...(body as Partial<DemoWorld['shifts'][0]>) })
  return Object.assign(byId(w.shifts, params.id), body, { template_id: undefined })
})
on('DELETE', '/shifts/:id', ({ params }) => {
  if (w.attendance.some((a) => a.shift_id === params.id)) throw new HttpError(409, 'shift_has_attendance', 'shift already has attendance')
  w.shifts = w.shifts.filter((s) => s.id !== params.id)
  return null
})
