/**
 * Demo API: system status, backups and the web-driven update (D-118).
 */
import { registerDemoScript } from '../../api/updateStream'
import { iso, uid } from '../world'
import { HttpError, WithStatus, bad, now, on, persist, requirePlatform, w } from './core'

on('GET', '/system/status', () => {
  requirePlatform()
  const done = [...w.backups].filter((b) => b.finished_at).sort((a, b) => b.finished_at!.localeCompare(a.finished_at!))
  const ok = done.find((b) => b.status === 'succeeded')
  const failed = done[0]?.status === 'failed'
  const age = (ms: number) => iso(new Date(Date.now() - ms))
  const hour = 3_600_000
  return {
    version: { running: 'v1.3.0' },
    update: { state: 'available', latest: 'v1.4.0', checked_at: age(hour) },
    backup: {
      state: failed ? 'failed' : !ok ? 'none' : Date.now() - Date.parse(ok.finished_at!) > 26 * hour ? 'stale' : 'ok',
      last_success_at: ok?.finished_at,
      size_bytes: ok?.size_bytes,
      includes_login_db: !!ok,
      last_failure_at: failed ? done[0].finished_at : undefined,
    },
    offsite: { state: 'ok', last_success_at: age(9 * hour), check_state: 'unknown' },
  }
})

on('GET', '/backups', () => (requirePlatform(), [...w.backups].sort((a, b) => b.created_at.localeCompare(a.created_at))))
on('POST', '/backups', () => {
  requirePlatform()
  const b = { id: uid(), object_key: `postgres/securepatrol-manual-${Date.now()}.dump`, status: 'pending' as const, trigger: 'manual' as const, requested_by: 'demo/admin', created_at: iso(now()) }
  w.backups.push(b)
  setTimeout(() => Object.assign(b, { status: 'succeeded', size_bytes: 18_600_000, started_at: iso(now()), finished_at: iso(now()) }) && persist(), 2500)
  return b
})

// Web-driven update (TAQ-37 Part 2 PR 5, D-118). Demo mode scripts a
// successful plan → apply → applied timeline; the fresh-OTP gate is
// implicit (the demo tab is "just signed in").
const demoUpdateTargets = new Map<string, string>()
on('POST', '/system/update/plan', ({ body }) => {
  requirePlatform()
  const target = String((body as { target?: string }).target ?? '').trim()
  if (!/^v\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?$/.test(target)) throw bad('invalid_target', 'target must match vX.Y.Z[-pre]')
  const requestId = uid()
  demoUpdateTargets.set(requestId, target)
  // Seed the script with the planned event only; apply() extends it.
  registerDemoScript(requestId, {
    cadence: 400,
    events: [{ state: 'planned', target, message: `demo: plan for ${target}` }],
  })
  return new WithStatus(201, { request_id: requestId })
})
on('POST', '/system/update/apply', ({ body }) => {
  requirePlatform()
  const requestId = String((body as { request_id?: string }).request_id ?? '')
  const target = demoUpdateTargets.get(requestId)
  if (!target) throw new HttpError(404, 'not_found', 'unknown request_id')
  // The agent's state machine (D-114 §2.1.5): pulling → verifying → backing_up
  // → applying → applied. Pacing matches a real host-agent: ~400 ms per step.
  registerDemoScript(requestId, {
    cadence: 500,
    events: [
      { state: 'pulling', message: 'demo: docker compose pull' },
      { state: 'verifying', message: 'demo: cosign verify', signer: 'cd-deploy.yml@refs/tags/v1' },
      { state: 'backing_up', message: 'demo: pre-update backup' },
      { state: 'applying', message: 'demo: docker compose up -d --wait' },
      { state: 'applied', target, message: `demo: /health reports ${target}` },
    ],
  })
  return new WithStatus(202, { request_id: requestId })
})
