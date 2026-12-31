/**
 * Demo API: patrol routes, schedules (D-038), live patrols and sessions.
 */
import type { PatrolRoute } from '../../types'
import { pdfBlob } from '../files'
import { expectations, newId, planPositionError, scheduleError, signedQR } from '../patrolDemo'
import { iso, uid, type DemoSchedule } from '../world'
import { HttpError, bad, byId, dateRange, guardName, inRange, notFound, now, on, w, type Body } from './core'
import { progress, summary } from './domain'

on('GET', '/patrol/routes', ({ query }) => w.routes.filter((r) => r.site_id === query.site_id && (query.active !== 'true' || r.active)))
on('GET', '/patrol/routes/:id', ({ params }) => byId(w.routes, params.id))
on('GET', '/sites/:id/qr-stickers', ({ params }) => {
  const site = byId(w.sites, params.id)
  const routes = w.routes.filter((r) => r.site_id === site.id && r.active && r.checkpoints.length > 0)
  if (routes.length === 0) throw new HttpError(404, 'no_active_checkpoints', 'the site has no checkpoint on an active route')
  const lines = ['Demo data: the real sticker sheet is made by the server (D-193).', '', ...routes.flatMap((r) => [`Rute: ${r.name}`, ...r.checkpoints.map((c) => `  ${c.name}`)])]
  return Object.assign(pdfBlob(`Stiker QR - ${site.name}`, lines), { __file: `stiker-qr-${site.id.split('-')[0]}.pdf` })
})

const schedulesOf = (routeId: string) => (w.route_schedules ??= {})[routeId] ?? []

type QRCheckpoint = PatrolRoute['checkpoints'][0] & { qr_signed?: boolean; qr_version?: number }
const normalizeRoute = (body: Body, base?: PatrolRoute): PatrolRoute => {
  const stored = new Map(((base?.checkpoints ?? []) as QRCheckpoint[]).map((c) => [c.id, c]))
  const cps = ((body.checkpoints as QRCheckpoint[]) ?? []).map((c, i) => {
    const old = c.id ? stored.get(c.id) : undefined
    const id = c.id || uid()
    // D-059: GPS positions are learned from scans; submitted values are ignored.
    c = { ...c, lat: old?.lat, lng: old?.lng }
    const custom = !!c.qr_code && !c.qr_code.startsWith('SP1:')
    // D-035: new codes are signed; signed codes stay; custom codes are legacy.
    if (old?.qr_signed || !custom) {
      const version = old?.qr_signed ? (old.qr_version ?? 1) : (old?.qr_version ?? 0) + 1
      return { ...c, id, qr_code: signedQR(id, version), qr_signed: true, qr_version: version, order_index: i }
    }
    return { ...c, id, qr_signed: false, qr_version: old?.qr_version ?? 0, order_index: i }
  })
  if (!String(body.name ?? '').trim()) throw bad('name_required', 'route name is required')
  if (cps.length === 0) throw bad('checkpoints_required', 'a route needs at least one checkpoint')
  return { ...(base ?? { id: uid(), site_id: String(body.site_id), created_at: iso(now()) }), name: String(body.name), active: body.active !== false, checkpoints: cps } as PatrolRoute
}
function checkPlans(siteId: string, body: Body) {
  const e = planPositionError(w, siteId, (body.checkpoints as never[]) ?? [])
  if (e) throw bad(e.code, e.msg)
}
on('POST', '/patrol/routes', ({ body }) => {
  checkPlans(String(body.site_id), body)
  const r = normalizeRoute(body)
  w.routes.push(r)
  return r
})
on('PUT', '/patrol/routes/:id', ({ params, body }) => {
  checkPlans(byId(w.routes, params.id).site_id, body)
  const r = normalizeRoute(body, byId(w.routes, params.id))
  w.routes = w.routes.map((x) => (x.id === r.id ? r : x))
  return r
})
on('POST', '/patrol/routes/:id/regenerate-qr', ({ params }) => {
  const r = byId(w.routes, params.id)
  r.checkpoints = (r.checkpoints as QRCheckpoint[]).map((c) => {
    const version = (c.qr_version ?? 0) + 1
    return { ...c, qr_code: signedQR(c.id, version), qr_signed: true, qr_version: version }
  })
  return r
})
on('GET', '/patrol/routes/:id/schedules', ({ params }) => ({ route_id: params.id, schedules: schedulesOf(byId(w.routes, params.id).id) }))
on('PUT', '/patrol/routes/:id/schedules', ({ params, body }) => {
  const r = byId(w.routes, params.id)
  const input = ((body.schedules as Partial<DemoSchedule>[]) ?? []).map((sc) => ({
    weekdays: [...new Set(sc.weekdays ?? [])].sort((a, b) => a - b), start_time: sc.start_time ?? '', end_time: sc.end_time || null,
    every_minutes: sc.every_minutes ?? null, grace_minutes: sc.grace_minutes ?? 15, active: sc.active !== false,
  }))
  const err = scheduleError(input)
  if (err) throw new HttpError(400, err.code, err.msg, err.field)
  const list: DemoSchedule[] = input.map((sc) => ({ id: newId(), route_id: r.id, created_at: iso(now()), updated_at: iso(now()), ...sc }))
  ;(w.route_schedules ??= {})[r.id] = list
  const ahead = expectations(w, r.site_id, Date.now(), Date.now() + 48 * 3600_000).filter((e) => e.route_id === r.id).length
  return { route_id: r.id, schedules: list, generated_expectations: ahead }
})
// Live socket (#38): demo has no backend, so no ticket — the Live tab keeps polling.
on('POST', '/ws/ticket', () => {
  throw notFound()
})
on('GET', '/patrol/live', ({ query }) =>
  w.sessions
    .filter((s) => s.site_id === query.site_id && s.status === 'in_progress')
    .map((s) => {
      const p = progress(s)
      const last = p.checkpoints.map((c) => c.scanned_at).filter(Boolean).sort().pop()
      return { guard_name: guardName(s.guard_id), last_scan_at: last, progress: p }
    }),
)
on('GET', '/patrol/sessions', ({ query }) =>
  w.sessions.filter((s) => s.site_id === query.site_id && inRange(s.started_at, dateRange(query.from, query.to))).sort((a, b) => b.started_at.localeCompare(a.started_at)).map(summary),
)
on('GET', '/patrol/sessions/:id', ({ params }) => progress(byId(w.sessions, params.id)))
