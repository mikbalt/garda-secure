import { queryOptions } from '@tanstack/react-query'
import apiClient, { apiGet } from '../client'
import { addDays, todayIn } from '../../lib/time'
import type { Floorplan, LivePatrol, PatrolRoute, RouteInput, RouteSchedule, RouteSchedules, SessionProgress, SessionSummary } from '../../types'

export const patrolRoutes = {
  key: ['patrol-routes'] as const,
  site: (siteId: string) => [...patrolRoutes.key, siteId] as const,
  list: (siteId: string) =>
    queryOptions({ queryKey: patrolRoutes.site(siteId), queryFn: () => apiGet<PatrolRoute[]>('/patrol/routes', { site_id: siteId }) }),
  create: (body: RouteInput & { site_id: string }) => apiClient.post<PatrolRoute>('/patrol/routes', body).then((r) => r.data),
  update: (id: string, body: RouteInput) => apiClient.put<PatrolRoute>(`/patrol/routes/${id}`, body).then((r) => r.data),
  /** Every printed code of the route stops matching (D-037). */
  regenerateQr: (id: string) => apiClient.post<PatrolRoute>(`/patrol/routes/${id}/regenerate-qr`).then((r) => r.data),
}

export const routeSchedules = {
  key: ['route-schedules'] as const,
  /** undefined: a route not saved yet; the call site keeps the query disabled. */
  of: (routeId: string | undefined) =>
    queryOptions({ queryKey: [...routeSchedules.key, routeId] as const, queryFn: () => apiGet<RouteSchedules>(`/patrol/routes/${routeId}/schedules`) }),
  /** Replaces the list; [] removes the schedule. */
  replace: (routeId: string, schedules: RouteSchedule[]) =>
    apiClient.put<RouteSchedules>(`/patrol/routes/${routeId}/schedules`, { schedules }).then((r) => r.data),
}

export const patrolLive = {
  key: ['patrol-live'] as const,
  site: (siteId: string) => [...patrolLive.key, siteId] as const,
  list: (siteId: string) => queryOptions({ queryKey: patrolLive.site(siteId), queryFn: () => apiGet<LivePatrol[]>('/patrol/live', { site_id: siteId }) }),
  /** Single-use ticket for the live socket (usePatrolLive). */
  ticket: (siteId: string) => apiClient.post<{ ticket: string; expires_in: number }>('/ws/ticket', { site_id: siteId }).then((r) => r.data),
}

export const patrolSessions = {
  key: ['patrol-sessions'] as const,
  site: (siteId: string) => [...patrolSessions.key, siteId] as const,
  range: (siteId: string, from: string, to: string) =>
    queryOptions({
      queryKey: [...patrolSessions.site(siteId), from, to] as const,
      queryFn: () => apiGet<SessionSummary[]>('/patrol/sessions', { site_id: siteId, from, to }),
    }),
  /** The last 60 days up to today in the site's zone (onboarding's test patrol); the API serves at most 62 days. */
  recent: (siteId: string, timezone: string) =>
    queryOptions({
      queryKey: [...patrolSessions.site(siteId), 'onboarding'] as const,
      queryFn: () => {
        const to = todayIn(timezone)
        return apiGet<SessionSummary[]>('/patrol/sessions', { site_id: siteId, from: addDays(to, -60), to })
      },
    }),
  // Detail keeps today's separate root 'patrol-session' (K1).
  byId: (id: string) => queryOptions({ queryKey: ['patrol-session', id] as const, queryFn: () => apiGet<SessionProgress>(`/patrol/sessions/${id}`) }),
}

export const floorplans = {
  key: ['floorplans'] as const,
  site: (siteId: string) => [...floorplans.key, siteId] as const,
  /** Image URLs are pre-signed for ~15 min, so the list is refreshed every 10 min (and on demand when an image fails to load). */
  list: (siteId: string) =>
    queryOptions({
      queryKey: floorplans.site(siteId),
      queryFn: () => apiGet<Floorplan[]>(`/sites/${siteId}/floorplans`),
      staleTime: 5 * 60_000,
      refetchInterval: 10 * 60_000,
    }),
  /** form: `file` and `name`. */
  upload: (siteId: string, form: FormData) =>
    apiClient.post<Floorplan>(`/sites/${siteId}/floorplans`, form, { headers: { 'Content-Type': 'multipart/form-data' } }).then((r) => r.data),
  remove: (siteId: string, id: string) => apiClient.delete<void>(`/sites/${siteId}/floorplans/${id}`).then((r) => r.data),
}
