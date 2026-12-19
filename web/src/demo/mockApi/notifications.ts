/**
 * Demo API: notification rules, channels and the delivery log.
 */
import { iso, uid, type DemoWorld } from '../world'
import { byId, now, on, w } from './core'

on('GET', '/notifications/event-types', () => ({ event_types: ['sos', 'sos_unacknowledged', 'sla_missed', 'absent', 'late_clock_in', 'incident_high', 'incident_filed', 'defect_opened', 'monthly_recap', 'patrol_not_started', 'chain_anchor'], channels: ['email', 'whatsapp'] }))
on('GET', '/notifications/channels', () => [
  { name: 'email', configured: !!w.channels.smtp?.host },
  { name: 'whatsapp', configured: !!w.channels.whatsapp?.phone_number_id },
])
on('GET', '/notifications/rules', ({ query }) => w.rules.filter((r) => r.site_id === query.site_id))
on('POST', '/notifications/rules', ({ body }) => {
  const r = { id: uid(), enabled: true, created_at: iso(now()), ...body } as DemoWorld['rules'][0]
  w.rules.push(r)
  return r
})
on('PUT', '/notifications/rules/:id', ({ params, body }) => Object.assign(byId(w.rules, params.id), { enabled: !!body.enabled }))
on('DELETE', '/notifications/rules/:id', ({ params }) => {
  w.rules = w.rules.filter((r) => r.id !== params.id)
  return null
})
on('GET', '/notifications/log', ({ query }) => w.log.filter((l) => (!query.site_id || l.site_id === query.site_id) && (!query.status || l.status === query.status)))

on('POST', '/notifications/log/:id/retry', ({ params }) => {
  Object.assign(byId(w.log, params.id), { status: 'queued', last_error: undefined })
  return { status: 'queued' }
})
