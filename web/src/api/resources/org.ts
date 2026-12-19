import { queryOptions } from '@tanstack/react-query'
import apiClient, { apiGet } from '../client'
import type { DashboardSummary, ManagedUser, Me, PasswordResetResult, Site, SiteInput, SiteOverview, UserCreateInput, UserCreateResult, UserUpdateInput } from '../../types'

export const sites = {
  key: ['sites'] as const,
  /** Active sites (the global site selector). */
  list: () => queryOptions({ queryKey: sites.key, queryFn: () => apiGet<Site[]>('/sites') }),
  /** Active and deactivated sites (admin). */
  withInactive: () => queryOptions({ queryKey: [...sites.key, 'all'] as const, queryFn: () => apiGet<Site[]>('/sites', { include_inactive: 'true' }) }),
  /** client_org_id is honoured on POST only; PUT /sites/:id/client moves a site. */
  create: (body: SiteInput) => apiClient.post<Site>('/sites', body).then((r) => r.data),
  update: (id: string, body: SiteInput) => apiClient.put<Site>(`/sites/${id}`, body).then((r) => r.data),
  setActive: (id: string, active: boolean) => apiClient.patch<Site>(`/sites/${id}/${active ? 'activate' : 'deactivate'}`).then((r) => r.data),
  setClient: (id: string, clientOrgId: string) => apiClient.put<Site>(`/sites/${id}/client`, { client_org_id: clientOrgId }).then((r) => r.data),
}

/** The signed-in principal as the API sees it (D-042). */
export const me = {
  key: ['me'] as const,
  // Changes only with a new token: cache it for the session.
  get: () => queryOptions({ queryKey: me.key, queryFn: () => apiGet<Me>('/me'), staleTime: 10 * 60_000, gcTime: 60 * 60_000 }),
}

/** Filter of GET /users; these four fields and the page size are the cache key. */
export interface UserFilter {
  q: string
  role: string
  status: 'all' | 'enabled' | 'disabled'
  first: number
}

/** Body of POST /users/:id/reset-password: e-mail a link, set this temporary password, or let the server pick one. */
export interface PasswordResetBody {
  send_email?: true
  temporary_password?: string
}

export const users = {
  key: ['users'] as const,
  list: ({ q, role, status, first }: UserFilter, max: number) =>
    queryOptions({
      queryKey: [...users.key, { q, role, status, first, max }] as const,
      queryFn: async () => {
        const res = await apiClient.get<ManagedUser[]>('/users', {
          params: { search: q || undefined, role: role || undefined, enabled: status === 'all' ? undefined : String(status === 'enabled'), first, max },
        })
        const total = Number(res.headers['x-total-count'])
        return { rows: res.data ?? [], total: Number.isFinite(total) ? total : (res.data ?? []).length }
      },
    }),
  create: (body: UserCreateInput) => apiClient.post<UserCreateResult>('/users', body).then((r) => r.data),
  update: (id: string, patch: UserUpdateInput) => apiClient.put<ManagedUser>(`/users/${id}`, patch).then((r) => r.data),
  resetPassword: (id: string, body: PasswordResetBody) => apiClient.post<PasswordResetResult>(`/users/${id}/reset-password`, body).then((r) => r.data),
  resetOtp: (id: string) =>
    apiClient.post<{ user_id: string; otp_removed: boolean; otp_configured: false }>(`/users/${id}/reset-otp`).then((r) => r.data),
  logout: (id: string) => apiClient.post<{ logged_out: true }>(`/users/${id}/logout`).then((r) => r.data),
}

export const dashboard = {
  key: ['dashboard'] as const,
  site: (siteId: string) => [...dashboard.key, siteId] as const,
  summary: (siteId: string) =>
    queryOptions({ queryKey: dashboard.site(siteId), queryFn: () => apiGet<DashboardSummary>('/dashboard/summary', { site_id: siteId }) }),
}

/** Every visible site on one page (D-142). */
export const dashboardSites = {
  key: ['dashboard-sites'] as const,
  list: () => queryOptions({ queryKey: dashboardSites.key, queryFn: () => apiGet<SiteOverview[]>('/dashboard/sites') }),
}
