/**
 * Demo API: install-wide ops alerts (platform-admin, D-027).
 */
import { iso, uid, type DemoWorld } from '../world'
import { HttpError, bad, byId, now, on, requirePlatform, w } from './core'

on('GET', '/notifications/ops-event-types', () => (requirePlatform(), { event_types: ['ops_backup_failed', 'ops_backup_stale', 'ops_sos_undelivered', 'ops_job_failing', 'ops_tenancy_inconsistent'], channels: ['email', 'whatsapp'] }))
on('GET', '/notifications/ops-rules', () => (requirePlatform(), w.opsRules))
on('POST', '/notifications/ops-rules', ({ body }) => {
  requirePlatform()
  if (!String(body.event_type ?? '').startsWith('ops_')) throw bad('invalid_event_type', 'unknown ops event')
  if (w.opsRules.some((r) => r.event_type === body.event_type && r.channel === body.channel && r.recipient === body.recipient)) throw new HttpError(409, 'duplicate', 'rule exists')
  const r = { id: uid(), enabled: true, created_by: 'demo/platform-admin', created_at: iso(now()), ...body } as DemoWorld['opsRules'][0]
  w.opsRules.push(r)
  return r
})
on('PUT', '/notifications/ops-rules/:id', ({ params, body }) => (requirePlatform(), Object.assign(byId(w.opsRules, params.id), { enabled: !!body.enabled })))
on('DELETE', '/notifications/ops-rules/:id', ({ params }) => {
  requirePlatform()
  w.opsRules = w.opsRules.filter((r) => r.id !== params.id)
  return null
})
on('GET', '/notifications/ops-log', ({ query }) => (requirePlatform(), w.opsLog.filter((l) => !query.status || l.status === query.status)))
on('POST', '/notifications/ops-log/:id/retry', ({ params }) => {
  requirePlatform()
  const l = byId(w.opsLog, params.id)
  if (l.status !== 'failed') throw new HttpError(409, 'not_failed', 'only failed deliveries can be retried')
  Object.assign(l, { status: 'queued', last_error: undefined })
  return { status: 'queued' }
})
