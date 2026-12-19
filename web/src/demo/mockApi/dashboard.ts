/**
 * Demo API: the site dashboard and the vendor overview (D-142).
 */
import type { Severity } from '../../types'
import { visibleSites } from '../mockPeople'
import { compliance } from '../patrolDemo'
import { wib } from '../world'
import { dayRange, on, rangeMs, requireRoles, siteOf, w } from './core'
import { dailyRows, guardSites } from './domain'

on('GET', '/dashboard/summary', ({ query }) => {
  const site = siteOf(query)
  const rows = dailyRows(site.id, dayRange())
  const weekly = Array.from({ length: 7 }, (_, i) => {
    const date = new Date(wib(i - 6, 0).getTime() + 7 * 3600_000).toISOString().slice(0, 10)
    const r = dailyRows(site.id, dayRange(date))
    return { date, present: r.filter((x) => x.status === 'present').length, late: r.filter((x) => x.status === 'late').length, absent: r.filter((x) => x.status === 'absent').length }
  })
  const open = w.incidents.filter((i) => i.site_id === site.id && i.status !== 'resolved')
  const bySev: Partial<Record<Severity, number>> = {}
  for (const i of open) bySev[i.severity as Severity] = (bySev[i.severity as Severity] ?? 0) + 1
  return {
    shifts_today: rows.length,
    attended_today: rows.filter((r) => r.status === 'present' || r.status === 'late').length,
    absent_today: rows.filter((r) => r.status === 'absent').length,
    active_patrols: w.sessions.filter((s) => s.site_id === site.id && s.status === 'in_progress').length,
    open_incidents: open.length,
    sos_alerts_unacknowledged: w.sos.filter((s) => s.site_id === site.id && !s.acknowledged_at).length,
    open_defects: w.defects.filter((d) => d.site_id === site.id && d.status !== 'resolved').length,
    attendance_pending_review: w.attendance.filter((a) => a.site_id === site.id && a.needs_review).length,
    weekly_attendance: weekly,
    incidents_by_severity: bySev,
  }
})
// Vendor overview (D-142): the demo seals no payroll month and records no SLA breach.
on('GET', '/dashboard/sites', () => {
  requireRoles('admin', 'supervisor')
  return visibleSites(w.sites).filter((s) => s.active !== false).map((s) => {
    const rows = dailyRows(s.id, dayRange())
    const client = w.clients?.find((c) => c.id === s.client_org_id)
    return {
      site_id: s.id, site_name: s.name, client: client ? { id: client.id, name: client.name } : null,
      open_incidents: w.incidents.filter((i) => i.site_id === s.id && i.status !== 'resolved').length,
      missed_patrols: compliance(w, s.id, ...rangeMs(dayRange())).totals.missed,
      absent_guards: rows.filter((r) => r.status === 'absent').length,
      shifts_today: rows.length,
      active_patrols: w.sessions.filter((x) => x.site_id === s.id && x.status === 'in_progress').length,
      sla_breaches: 0,
      active_guards: w.guards.filter((g) => g.status === 'active' && guardSites(g).includes(s.id)).length,
      last_sealed_month: null,
    }
  })
})
