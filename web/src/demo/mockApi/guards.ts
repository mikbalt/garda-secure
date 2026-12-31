/**
 * Demo API: guards, their locations (TAQ-30) and PINs.
 */
import { iso, uid, type DemoWorld } from '../world'
import { HttpError, bad, byId, now, on, w } from './core'
import { guardSites } from './domain'

const guardView = (g: DemoWorld['guards'][0]) => ({ ...g, site_ids: guardSites(g) })
function closeRoster(g: DemoWorld['guards'][0]) {
  const left = (siteId: string) => !guardSites(g).includes(siteId)
  w.templates.filter((t) => t.guard_id === g.id && left(t.site_id)).forEach((t) => (t.active = false))
  w.shifts = w.shifts.filter((s) => !(s.guard_id === g.id && left(s.site_id) && Date.parse(s.start_time) > Date.now() && !w.attendance.some((a) => a.shift_id === s.id)))
}
/** Like repository.CloseRosterOnDeactivation (D-170): shifts within 24 hours keep the SOS of a running shift (D-110). */
function closeRosterOnDeactivation(g: DemoWorld['guards'][0]) {
  const bound = Date.now() + 86_400_000
  w.templates.filter((t) => t.guard_id === g.id).forEach((t) => (t.active = false))
  w.shifts = w.shifts.filter((s) => !(s.guard_id === g.id && Date.parse(s.start_time) > bound && !w.attendance.some((a) => a.shift_id === s.id)))
}
/** Applies a change of locations; refused while the guard is on a shift at one being left. */
function changeSites(g: DemoWorld['guards'][0], change: () => void) {
  const before = { ...g, site_ids: [...(g.site_ids ?? [])] }
  change()
  const after = guardSites(g)
  const window = 15 * 60_000
  const onDuty = w.shifts.some(
    (s) =>
      s.guard_id === g.id && guardSites(before).includes(s.site_id) && !after.includes(s.site_id) &&
      Date.parse(s.start_time) - window <= Date.now() && Date.parse(s.end_time) + window > Date.now() &&
      !w.attendance.some((a) => a.shift_id === s.id && a.clock_out_at),
  )
  if (onDuty) {
    Object.assign(g, before)
    throw new HttpError(409, 'guard_on_duty', 'this guard is on a shift at a location being removed')
  }
  closeRoster(g)
}
on('GET', '/guards', ({ query }) => w.guards.filter((g) => !query.site_id || guardSites(g).includes(query.site_id)).map(guardView))
on('GET', '/guards/:id', ({ params }) => guardView(byId(w.guards, params.id)))
on('POST', '/guards', ({ body }) => {
  if (!body.site_id) throw bad('site_id_required', 'site_id is required')
  const g = { id: uid(), has_pin: false, role: 'guard', status: 'active', created_at: iso(now()), updated_at: iso(now()), ...body } as DemoWorld['guards'][0]
  w.guards.push(g)
  return guardView(g)
})
on('PUT', '/guards/:id', ({ params, body }) => {
  const g = byId(w.guards, params.id)
  const wasActive = g.status === 'active'
  changeSites(g, () => {
    // Moving the home site drops it as such; it stays only if site_ids lists it.
    const home = g.site_id
    g.site_ids = (g.site_ids ?? []).filter((id) => id !== home)
    Object.assign(g, body, { updated_at: iso(now()) })
    g.site_ids = (g.site_ids ?? []).filter((id) => id !== g.site_id)
  })
  if (wasActive && g.status !== 'active') closeRosterOnDeactivation(g)
  return guardView(g)
})
on('PUT', '/guards/:id/sites', ({ params, body }) => {
  const g = byId(w.guards, params.id)
  changeSites(g, () => (g.site_ids = (body as { site_ids: string[] }).site_ids.filter((id) => id !== g.site_id)))
  return guardView(g)
})
on('PUT', '/guards/:id/pin', ({ params, body }) => {
  if (!/^\d{4,6}$/.test(String(body.pin ?? ''))) throw bad('invalid_pin', 'PIN must be 4–6 digits')
  if (['1234', '0000', '1111', '123456'].includes(String(body.pin))) throw bad('weak_pin', 'PIN is too easy to guess')
  Object.assign(byId(w.guards, params.id), { has_pin: true, pin_locked_until: undefined })
  return { has_pin: true }
})
