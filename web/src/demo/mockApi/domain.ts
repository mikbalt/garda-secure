/**
 * Domain computations of the demo API (ports of the backend logic) that
 * several resource files share: patrol progress, attendance rows and the
 * monthly recap, guard locations, amended incidents and placeholder photos.
 */
import type { CheckpointProgress, DailyAttendanceRow, DailyStatus, MonthlyRecapRow, PatrolSession, SessionProgress, SessionSummary } from '../../types'
import { aggregateRecap } from '../../lib/recap'
import { sessionSchedule } from '../patrolDemo'
import type { DemoWorld } from '../world'
import { byId, guardName, hasRole, inRange, w } from './core'

export function progress(s: PatrolSession): SessionProgress & { checkpoints: CheckpointProgress[] } {
  const route = byId(w.routes, s.route_id)
  const scans = w.scans.filter((x) => x.session_id === s.id)
  const ended = s.status !== 'in_progress'
  let anchor = Date.parse(s.started_at)
  let scanned = 0
  let next: number | undefined
  const checkpoints: CheckpointProgress[] = route.checkpoints.map((cp, i) => {
    const sc = scans.filter((x) => x.checkpoint_id === cp.id).sort((a, b) => a.scanned_at.localeCompare(b.scanned_at))[0]
    const due = cp.sla_minutes ? anchor + cp.sla_minutes * 60_000 : undefined
    const out: CheckpointProgress = { ...cp, due_at: due ? new Date(due).toISOString() : undefined, status: 'pending' }
    if (sc) {
      scanned++
      out.scan_id = sc.id
      out.scanned_at = sc.scanned_at
      out.method = sc.method
      out.scanned_by = sc.guard_id
      out.scan_flags = sc.flags?.length ? sc.flags : undefined
      out.status = due && Date.parse(sc.scanned_at) > due ? 'late' : 'on_time'
      anchor = Date.parse(sc.scanned_at)
    } else {
      out.status = ended ? 'missed' : due && Date.now() > due ? 'overdue' : 'pending'
      if (next === undefined && !ended) next = i
      if (due) anchor = due
    }
    return out
  })
  const total = route.checkpoints.length
  return {
    session: s, route_name: route.name, checkpoints, total, scanned,
    completion_pct: total ? Math.round((scanned / total) * 1000) / 10 : 0, next_index: next,
  }
}

export function summary(s: PatrolSession): SessionSummary {
  const p = progress(s)
  return {
    session_id: s.id, route_id: s.route_id, route_name: p.route_name, guard_id: s.guard_id, guard_name: guardName(s.guard_id),
    started_at: s.started_at, ended_at: s.ended_at, status: s.status, total_checkpoints: p.total, scanned_count: p.scanned,
    sla_breaches: p.checkpoints.filter((c) => c.status === 'late' || c.status === 'overdue').length, completion_pct: p.completion_pct,
    flagged_scans: w.scans.filter((x) => x.session_id === s.id && (x.flags?.length ?? 0) > 0).length,
    // D-035: session flags and the scheduled patrol it satisfied.
    flags: (s as { flags?: string[] }).flags ?? [], ...sessionSchedule(w, s),
  } as SessionSummary
}

export function dailyRows(siteId: string, range: [Date, Date]): DailyAttendanceRow[] {
  return w.shifts
    .filter((s) => s.site_id === siteId && inRange(s.start_time, range))
    .sort((a, b) => a.start_time.localeCompare(b.start_time))
    .map((s) => {
      const g = w.guards.find((x) => x.id === s.guard_id)
      const a = w.attendance.find((x) => x.shift_id === s.id)
      const hours = a?.clock_in_at && a.clock_out_at ? (Date.parse(a.clock_out_at) - Date.parse(a.clock_in_at)) / 3_600_000 : 0
      return {
        shift_id: s.id, guard_id: s.guard_id, guard_name: g?.name ?? '—',
        // As the API: client users get no employee ID (the key is left out, so exports have no column).
        ...(hasRole('admin', 'supervisor', 'hr') && { employee_id: g?.employee_id }),
        shift_start: s.start_time, shift_end: s.end_time, attendance_id: a?.id, status: a?.status ?? 'pending',
        clock_in_at: a?.clock_in_at, clock_out_at: a?.clock_out_at, late_minutes: a?.late_minutes ?? 0,
        early_out_minutes: a?.early_out_minutes ?? 0, hours_worked: Math.round(hours * 10) / 10,
        needs_review: a?.needs_review ?? false, override_reason: a?.override_reason, selfie_object_key: a?.selfie_object_key,
        flags: a?.flags ?? [],
      }
    })
}

/** Monthly recap per guard-day in the site's time zone (FR-REP-05, see lib/recap). */
export function monthly(siteId: string, range: [Date, Date]): MonthlyRecapRow[] {
  const daily = dailyRows(siteId, range)
  const tz = w.sites.find((s) => s.id === siteId)?.timezone ?? 'Asia/Jakarta'
  const counts = aggregateRecap(
    daily.map((r) => ({ guard_id: r.guard_id, start: r.shift_start, status: r.status as DailyStatus, early_out: r.early_out_minutes > 0, hours: r.hours_worked })),
    tz,
  )
  const rows = new Map<string, MonthlyRecapRow>()
  for (const r of daily) {
    if (!rows.has(r.guard_id)) rows.set(r.guard_id, { guard_id: r.guard_id, guard_name: r.guard_name, ...('employee_id' in r && { employee_id: r.employee_id }), ...counts.get(r.guard_id)! })
  }
  for (const s of w.sessions.filter((x) => x.site_id === siteId && inRange(x.started_at, range))) {
    const m = rows.get(s.guard_id)
    if (!m) continue
    const p = progress(s)
    m.patrol_completion_pct = Math.round(((m.patrol_completion_pct * m.patrol_sessions + p.completion_pct) / (m.patrol_sessions + 1)) * 10) / 10
    m.patrol_sessions++
  }
  return [...rows.values()].sort((a, b) => a.guard_name.localeCompare(b.guard_name))
}

/** A guard works at the home site and at the extra ones kept in site_ids (TAQ-30). */
export const guardSites = (g: DemoWorld['guards'][0]) => (g.site_id ? [g.site_id, ...(g.site_ids ?? []).filter((id) => id !== g.site_id)] : [])

/** A neutral placeholder photo (SVG) so demo photos render offline. */
export function photoUrl(key: string): string {
  const kind = key.split('/')[2] ?? 'photo'
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="640" height="420"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#1e293b"/><stop offset="1" stop-color="#334155"/></linearGradient></defs><rect width="640" height="420" fill="url(#g)"/><text x="320" y="215" fill="#94a3b8" font-family="sans-serif" font-size="26" text-anchor="middle">Demo ${kind} photo</text></svg>`
  return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg)
}

/** Incident with the latest amendment per field applied (F7). */
export function effective<T extends { id: string; type: string; severity: string; description?: string | null; location?: string | null }>(i: T) {
  const out: Record<string, unknown> = { ...i, amended: false }
  for (const a of w.amendments.filter((x) => x.incident_id === i.id).sort((x, y) => x.created_at.localeCompare(y.created_at))) {
    out.amended = true
    for (const [k, v] of Object.entries(a.changes as Record<string, string>)) {
      if (out[`original_${k}`] === undefined && (i as Record<string, unknown>)[k] !== v) out[`original_${k}`] = (i as Record<string, unknown>)[k]
      out[k] = v
    }
  }
  return out as T & { amended: boolean }
}
