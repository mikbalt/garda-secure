/**
 * Demo API: tablets (devices).
 */
import { iso, uid } from '../world'
import { demoHealth } from '../mockPeople'
import { HttpError, bad, byId, now, on, requireRoles, w } from './core'

on('GET', '/devices', () => w.devices.map((d, i) => ({ ...d, ...demoHealth(d, i), push_enabled: d.status === 'active' && i % 2 === 0 })))
on('PUT', '/devices/:id', ({ params, body }) => {
  const d = byId(w.devices, params.id)
  if (body.status === 'active' && d.status === 'revoked') throw new HttpError(409, 'device_revoked', 'a revoked tablet pairs again by QR')
  if (body.status === 'active' && !body.site_id) throw bad('site_required', 'assign a site before activating the device')
  return Object.assign(d, body, { updated_at: iso(now()), approved_at: d.approved_at ?? (body.status === 'active' ? iso(now()) : undefined) })
})

// Pair a tablet (D-195) or a guard's phone (D-196) by QR: a demo device "scans" 4 s after the QR opens.
// Kept in memory only, like the codes of the real API.
type DemoPair = { id: string; site_id: string; guard_id?: string; created: number; state: 'open' | 'cancelled' | 'approved' | 'denied'; device?: string }
const pairs = new Map<string, DemoPair>()
type DemoPhone = { id: string; guard_id: string; site_id: string; label: string; created_at: string; expires_at: string; last_seen_at?: string; revoked_at?: string; revoked_reason?: string }
const phones: DemoPhone[] = []
const SCAN_AFTER = 4_000
function pairView(p: DemoPair) {
  const t = now().getTime()
  const scannedAt = p.created + SCAN_AFTER
  const scanned = p.state !== 'cancelled' && (p.state !== 'open' || t >= scannedAt)
  const state =
    p.state === 'open' ? (!scanned ? (t >= p.created + 600_000 ? 'expired' : 'open') : t >= scannedAt + 300_000 ? 'approval_expired' : 'scanned') : p.state
  return {
    id: p.id,
    state,
    expires_at: iso(new Date(p.created + 600_000)),
    ...(scanned ? { device_label: p.guard_id ? 'Chrome, Android 14' : 'Samsung SM-T220', approval_expires_at: iso(new Date(scannedAt + 300_000)) } : {}),
    ...(p.device ? { device: { kind: p.guard_id ? 'phone' : 'tablet', id: p.device } } : {}),
  }
}
const pairOf = (id?: string) => {
  const p = id && pairs.get(id)
  if (!p) throw new HttpError(404, 'not_found', 'not found')
  return p
}
on('POST', '/pair-tokens', ({ body }) => {
  requireRoles('admin', 'supervisor')
  if (body.scope !== 'site' && body.scope !== 'guard') throw bad('invalid_scope', 'scope must be site or guard')
  const site = byId(w.sites, body.site_id as string)
  if (body.scope === 'guard' && !body.guard_id) throw bad('guard_id_required', 'guard_id is required')
  const guard = body.scope === 'guard' ? byId(w.guards, body.guard_id as string) : undefined
  const p: DemoPair = { id: uid(), site_id: site.id, guard_id: guard?.id, created: now().getTime(), state: 'open' }
  pairs.set(p.id, p)
  const code = 'DEMO0-' + p.id.replace(/[^0-9]/g, '').padEnd(5, '7').slice(0, 5)
  return { id: p.id, code, url: `${window.location.origin}/pair/${code}`, expires_at: iso(new Date(p.created + 600_000)) }
})
on('GET', '/pair-tokens/:id', ({ params }) => pairView(pairOf(params.id)))
for (const [verb, to] of [['approve', 'approved'], ['deny', 'denied']] as const) {
  on('POST', `/pair-tokens/:id/${verb}`, ({ params }) => {
    const p = pairOf(params.id)
    const v = pairView(p)
    if (v.state === 'open') throw new HttpError(409, 'pair_not_scanned', 'no device has scanned the code yet')
    if (v.state === 'approval_expired') throw new HttpError(410, 'pair_approval_expired', 'not approved in time')
    if (v.state !== 'scanned') throw new HttpError(409, 'pair_decided', 'already decided')
    p.state = to
    if (to === 'approved' && p.guard_id) {
      p.device = uid()
      const at = iso(now())
      for (const old of phones) if (old.guard_id === p.guard_id && !old.revoked_at) Object.assign(old, { revoked_at: at, revoked_reason: 'replaced' })
      phones.unshift({ id: p.device, guard_id: p.guard_id, site_id: p.site_id, label: 'Chrome, Android 14', created_at: at, expires_at: iso(new Date(now().getTime() + 90 * 86_400_000)) })
    }
    else if (to === 'approved') {
      const at = iso(now())
      p.device = uid()
      w.devices.push({ id: p.device, keycloak_realm: 'demo', keycloak_user_id: 'tablet-' + p.device, name: 'Samsung SM-T220', site_id: p.site_id, status: 'active',
        approved_by: 'demo/admin', approved_at: at, created_at: at, updated_at: at, push_enabled: false })
    }
    return pairView(p)
  })
}
on('DELETE', '/pair-tokens/:id', ({ params }) => {
  const p = pairOf(params.id)
  if (['scanned', 'approval_expired', 'approved', 'denied'].includes(pairView(p).state)) throw new HttpError(409, 'pair_code_used', 'already scanned')
  p.state = 'cancelled'
  return null
})

on('GET', '/guards/:id/phones', ({ params }) => phones.filter((p) => p.guard_id === byId(w.guards, params.id).id))
on('DELETE', '/guard-phones/:id', ({ params }) => {
  requireRoles('admin', 'supervisor')
  const p = phones.find((x) => x.id === params.id)
  if (!p) throw new HttpError(404, 'not_found', 'not found')
  if (!p.revoked_at) Object.assign(p, { revoked_at: iso(now()), revoked_reason: 'supervisor' })
  return null
})
