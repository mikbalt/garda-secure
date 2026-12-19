import { infiniteQueryOptions, queryOptions } from '@tanstack/react-query'
import apiClient, { apiGet } from '../client'
import { apiGetPage, nextOffset } from '../paging'
import { addDays, todayIn, zonedToUtcIso } from '../../lib/time'
import type {
  AuditPage,
  DefectReport,
  FlagPage,
  FlagRow,
  Incident,
  IncidentAmendment,
  IncidentDetail,
  SosAlert,
  VisitorDetail,
  VisitorLog,
  WorkflowStatus,
} from '../../types'

/** Filter of the incidents list; with the site it is the cache key. Moved from incidents/incidentFilter. */
export interface IncidentFilter {
  from: string
  to: string
  type: string
  severity: string
  status: string
}

/** Body of POST /incidents/:id/amendments: changes of type, severity, description or location; the original stays. */
export interface IncidentAmendmentBody {
  changes: Record<string, string>
  reason: string
}

/** Incidents per page (the API allows up to 1000). */
const INCIDENT_PAGE = 50

export const incidents = {
  key: ['incidents'] as const,
  site: (siteId: string) => [...incidents.key, siteId] as const,
  /** The last 7 days up to today in the site's zone (dashboard). The key leaves the day out: the dashboard polls it. */
  recent: (siteId: string, timezone: string) =>
    queryOptions({
      queryKey: [...incidents.site(siteId), 'recent'] as const,
      queryFn: () => {
        const to = todayIn(timezone)
        return apiGet<Incident[]>('/incidents', { site_id: siteId, from: addDays(to, -6), to })
      },
    }),
  paged: (siteId: string, filter: IncidentFilter) =>
    infiniteQueryOptions({
      queryKey: [...incidents.site(siteId), 'paged', filter] as const,
      queryFn: ({ pageParam }) => apiGetPage<Incident>('/incidents', { site_id: siteId, ...filter, limit: INCIDENT_PAGE, offset: pageParam }),
      initialPageParam: 0,
      getNextPageParam: nextOffset,
    }),
  // Detail keeps today's separate root 'incident' (K1).
  byId: (id: string) => queryOptions({ queryKey: ['incident', id] as const, queryFn: () => apiGet<IncidentDetail>(`/incidents/${id}`) }),
  setStatus: (id: string, status: WorkflowStatus) => apiClient.put<Incident>(`/incidents/${id}/status`, { status }).then((r) => r.data),
  amend: (id: string, body: IncidentAmendmentBody) => apiClient.post<IncidentAmendment>(`/incidents/${id}/amendments`, body).then((r) => r.data),
}

function sosRows(data: unknown): SosAlert[] {
  if (Array.isArray(data)) return data as SosAlert[]
  const r = (data as { rows?: unknown } | null)?.rows
  return Array.isArray(r) ? (r as SosAlert[]) : []
}

const newestFirst = (a: SosAlert, b: SosAlert) => b.fired_at.localeCompare(a.fired_at)

/** SOS history page size (the API pages by 200, `X-Total-Count`). */
const SOS_PAGE = 200

export const sos = {
  key: ['sos'] as const,
  site: (siteId: string) => [...sos.key, siteId] as const,
  /**
   * Unacknowledged alerts of every site the user can see, newest first, independent of the selected site
   * (`GET /sos/active`, D-040: realm-wide, narrowed by site scoping, at most 100 rows).
   */
  active: () =>
    queryOptions({
      queryKey: [...sos.key, 'active'] as const,
      queryFn: async () =>
        sosRows(await apiGet<unknown>('/sos/active'))
          .filter((a) => !a.acknowledged_at)
          .sort(newestFirst),
    }),
  unack: (siteId: string) =>
    queryOptions({ queryKey: [...sos.site(siteId), 'unack'] as const, queryFn: () => apiGet<SosAlert[]>('/sos', { site_id: siteId, unack_only: true }) }),
  history: (siteId: string) =>
    infiniteQueryOptions({
      queryKey: [...sos.site(siteId), 'history'] as const,
      queryFn: ({ pageParam }) => apiGetPage<SosAlert>('/sos', { site_id: siteId, limit: SOS_PAGE, offset: pageParam }),
      initialPageParam: 0,
      getNextPageParam: nextOffset,
    }),
  acknowledge: (id: string) => apiClient.post<SosAlert>(`/sos/${id}/acknowledge`).then((r) => r.data),
}

export const defects = {
  key: ['defects'] as const,
  site: (siteId: string) => [...defects.key, siteId] as const,
  /** Up to 1000 reports: the API maximum per request; more is unusual for one site's board. */
  board: (siteId: string) =>
    queryOptions({ queryKey: [...defects.site(siteId), 'board'] as const, queryFn: () => apiGetPage<DefectReport>('/defects', { site_id: siteId, limit: 1000 }) }),
  setStatus: (id: string, status: WorkflowStatus) => apiClient.put<DefectReport>(`/defects/${id}/status`, { status }).then((r) => r.data),
}

export const visitors = {
  key: ['visitors'] as const,
  site: (siteId: string) => [...visitors.key, siteId] as const,
  range: (siteId: string, from: string, to: string) =>
    queryOptions({
      queryKey: [...visitors.site(siteId), from, to] as const,
      queryFn: () => apiGetPage<VisitorLog>('/visitors', { site_id: siteId, from, to, limit: 1000 }),
    }),
  // Detail keeps today's separate root 'visitor-detail' (K1).
  byId: (id: string) => queryOptions({ queryKey: ['visitor-detail', id] as const, queryFn: () => apiGet<VisitorDetail>(`/visitors/${id}`) }),
}

/** Filter of GET /flags; days are read in the zone passed with it. Moved from Flags. */
export interface FlagFilter {
  site: string
  guard: string
  flag: string
  status: '' | 'false' | 'true'
  from: string
  to: string
}

export const flags = {
  key: ['flags'] as const,
  pageSize: 50,
  page: (filter: FlagFilter, offset: number, tz: string) =>
    queryOptions({
      queryKey: [...flags.key, filter, offset, tz] as const,
      queryFn: () =>
        apiGet<FlagPage>('/flags', {
          site_id: filter.site,
          guard_id: filter.guard,
          flag: filter.flag,
          reviewed: filter.status,
          from: zonedToUtcIso(filter.from, '00:00', tz),
          to: zonedToUtcIso(addDays(filter.to, 1), '00:00', tz),
          limit: flags.pageSize,
          offset,
        }),
    }),
  review: (r: Pick<FlagRow, 'kind' | 'record_id' | 'flag'>) =>
    apiClient
      .post<{ already_reviewed?: boolean; reviewed_by?: string }>('/flags/review', { kind: r.kind, record_id: r.record_id, flag: r.flag })
      .then((res) => res.data),
}

/** Filter of GET /audit; days are read in the zone passed with it. Moved from Audit. */
export interface AuditFilter {
  from: string
  to: string
  actor: string
  resource: string
}

export const audit = {
  key: ['audit'] as const,
  pageSize: 50,
  page: (filter: AuditFilter, offset: number, tz: string) =>
    queryOptions({
      queryKey: [...audit.key, filter, offset, tz] as const,
      queryFn: () =>
        apiGet<AuditPage>('/audit', {
          from: zonedToUtcIso(filter.from, '00:00', tz),
          to: zonedToUtcIso(addDays(filter.to, 1), '00:00', tz),
          actor: filter.actor.trim(),
          resource_type: filter.resource,
          limit: audit.pageSize,
          offset,
        }),
    }),
}
