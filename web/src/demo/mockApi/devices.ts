/**
 * Demo API: tablets (devices).
 */
import { iso } from '../world'
import { demoHealth } from '../mockPeople'
import { bad, byId, now, on, w } from './core'

on('GET', '/devices', () => w.devices.map((d, i) => ({ ...d, ...demoHealth(d, i), push_enabled: d.status === 'active' && i % 2 === 0 })))
on('PUT', '/devices/:id', ({ params, body }) => {
  const d = byId(w.devices, params.id)
  if (body.status === 'active' && !body.site_id) throw bad('site_required', 'assign a site before activating the device')
  return Object.assign(d, body, { updated_at: iso(now()), approved_at: d.approved_at ?? (body.status === 'active' ? iso(now()) : undefined) })
})
on('POST', '/devices/:id/reset', ({ params }) => {
  const d = byId(w.devices, params.id)
  return Object.assign(d, { status: 'pending', last_seen_at: null, push_enabled: false, updated_at: iso(now()) })
})
