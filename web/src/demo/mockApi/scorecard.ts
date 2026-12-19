/**
 * Demo API: the client scorecard and its targets (TAQ-28).
 */
import type { ScorecardMetrics, ScorecardTargets } from '../../types'
import { recapTotals } from '../../lib/recap'
import { visibleSites } from '../mockPeople'
import { compliance } from '../patrolDemo'
import { hasRole, inRange, monthRange, on, rangeMs, requireRoles, siteOf, w } from './core'
import { monthly } from './domain'

// Scorecard (TAQ-28): the demo has one client per demo realm and no targets until saved.
const noTargets: ScorecardTargets = { patrol_completion_pct: null, schedule_compliance_pct: null, attendance_pct: null, on_time_pct: null, sos_response_minutes: null }
const targetsBy = new Map<string, ScorecardTargets>()
function scorecardMetrics(siteIds: string[], month: string): ScorecardMetrics {
  const range = monthRange(month)
  const t = recapTotals(siteIds.flatMap((id) => monthly(id, range)))
  const comp = siteIds.map((id) => compliance(w, id, ...rangeMs(range)).totals)
  const sum = (k: 'started_on_time' | 'late' | 'missed') => comp.reduce((n, c) => n + c[k], 0)
  const decided = sum('started_on_time') + sum('late') + sum('missed')
  const attended = t.present + t.late
  const shifts = attended + t.absent
  const sos = w.sos.filter((s) => siteIds.includes(s.site_id) && inRange(s.received_at, range))
  const answered = sos.flatMap((s) => (s.acknowledged_at && s.received_at ? [(Date.parse(s.acknowledged_at) - Date.parse(s.received_at)) / 60_000] : [])).sort((a, b) => a - b)
  const round1 = (v: number) => Math.round(v * 10) / 10
  const share = (part: number, whole: number) => (whole ? round1((part / whole) * 100) : null)
  return {
    patrol_completion_pct: t.patrol_sessions ? t.patrol_completion_pct : null,
    schedule_compliance_pct: share(sum('started_on_time'), decided),
    attendance_pct: share(attended, shifts),
    on_time_pct: share(t.present, attended),
    sos_response_minutes: answered.length ? round1((answered[Math.floor((answered.length - 1) / 2)] + answered[Math.floor(answered.length / 2)]) / 2) : null,
    patrol_sessions: t.patrol_sessions, scheduled_patrols: decided, shifts, sla_breaches: 0, sos_alerts: sos.length, sos_acknowledged: answered.length,
  }
}
on('GET', '/reports/scorecard', ({ query }) => {
  const site = siteOf(query)
  const month = query.month ?? new Date().toISOString().slice(0, 7)
  const before = new Date(Date.parse(month + '-01T00:00:00Z') - 86_400_000).toISOString().slice(0, 7)
  const sites = visibleSites(w.sites).filter((s) => s.client_org_id === site.client_org_id)
  const both = (ids: string[]) => ({ current: scorecardMetrics(ids, month), previous: scorecardMetrics(ids, before) })
  return {
    site_id: site.id, month, previous_month: before, client: null,
    targets: targetsBy.get(site.client_org_id ?? '') ?? noTargets, can_edit_targets: hasRole('admin'),
    total: both(sites.map((s) => s.id)),
    sites: sites.map((s) => ({ site_id: s.id, site_name: s.name, ...both([s.id]) })),
  }
})
on('PUT', '/reports/scorecard/targets', ({ query, body }) => {
  requireRoles('admin')
  const site = siteOf(query)
  const targets = { ...noTargets, ...(body as Partial<ScorecardTargets>) }
  targetsBy.set(site.client_org_id ?? '', targets)
  return { site_id: site.id, targets }
})
