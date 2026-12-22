/**
 * Demo API: attendance, patrol, incident and guard KPI reports.
 */
import type { GuardKpiRow } from '../../types'
import { recapTotals } from '../../lib/recap'
import { compliance, guardSchedule } from '../patrolDemo'
import { dateRange, dayRange, inRange, monthRange, on, rangeMs, requireRoles, siteOf, w } from './core'
import { dailyRows, effective, monthly, progress, summary } from './domain'

on('GET', '/reports/attendance/daily', ({ query }) => ({ site_id: query.site_id, date: query.date, rows: dailyRows(siteOf(query).id, dayRange(query.date)) }))
on('GET', '/reports/attendance/monthly', ({ query }) => {
  const rows = monthly(siteOf(query).id, monthRange(query.month))
  return {
    site_id: query.site_id, month: query.month, rows, totals: recapTotals(rows),
    patrol_compliance: compliance(w, siteOf(query).id, ...rangeMs(monthRange(query.month))).totals,
  }
})

on('GET', '/reports/attendance/timesheet', ({ query }) => {
  requireRoles('admin', 'supervisor', 'hr')
  const site = siteOf(query)
  return { site_id: site.id, timezone: site.timezone, rows: dailyRows(site.id, dateRange(query.from, query.to)) }
})

on('GET', '/reports/patrol-compliance', ({ query }) => ({ site_id: query.site_id, from: query.from, to: query.to, ...compliance(w, siteOf(query).id, ...rangeMs(dateRange(query.from, query.to))) }))
on('GET', '/reports/patrol/sessions', ({ query }) => ({
  site_id: query.site_id,
  rows: w.sessions.filter((s) => s.site_id === query.site_id && inRange(s.started_at, dateRange(query.from, query.to))).map(summary),
}))
on('GET', '/reports/incidents', ({ query }) =>
  w.incidents
    .map(effective)
    .filter((i) => i.site_id === query.site_id && (!query.type || i.type === query.type) && (!query.severity || i.severity === query.severity) && (!query.status || i.status === query.status) && (!query.from || inRange(i.occurred_at, dateRange(query.from, query.to))))
    .sort((a, b) => b.occurred_at.localeCompare(a.occurred_at)),
)
on('GET', '/reports/guards/kpi', ({ query }): { site_id?: string; rows: GuardKpiRow[] } => ({
  site_id: query.site_id,
  rows: monthly(siteOf(query).id, dateRange(query.from, query.to)).map((m) => {
    const decided = m.present + m.late + m.absent
    return {
      guard_id: m.guard_id, guard_name: m.guard_name,
      attendance_rate_pct: decided ? Math.round(((m.present + m.late) / decided) * 1000) / 10 : 0,
      on_time_rate_pct: m.present + m.late ? Math.round((m.present / (m.present + m.late)) * 1000) / 10 : 0,
      patrol_completion_pct: m.patrol_completion_pct,
      incidents_filed: w.incidents.filter((i) => i.guard_id === m.guard_id).length,
      sla_breaches: w.sessions
        .filter((s) => s.guard_id === m.guard_id && s.site_id === query.site_id)
        .reduce((n, s) => n + progress(s).checkpoints.filter((c) => c.status === 'late' || c.status === 'overdue').length, 0),
      ...guardSchedule(w, String(query.site_id), ...rangeMs(dateRange(query.from, query.to)), m.guard_id),
    } as GuardKpiRow
  }),
}))

on('POST', '/reports/share-audit', () => null)
