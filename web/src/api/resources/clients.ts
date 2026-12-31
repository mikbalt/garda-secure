import { queryOptions } from '@tanstack/react-query'
import apiClient, { apiGet } from '../client'
import type { ClientOrg } from '../../types'

/** Body of POST/PUT /clients; home_realm is sent only on create. Moved from ClientsTab. */
export interface ClientBody {
  name: string
  home_realm?: string | null
}

export const clients = {
  key: ['clients'] as const,
  // 409 clients_disabled / 403 vendor_admin_required only change with the server config. Re-asking
  // whenever a form mounts reset the page that showed the form, which reopened it: a loop (TAQ-145).
  list: () => queryOptions({ queryKey: clients.key, queryFn: () => apiGet<ClientOrg[]>('/clients'), retryOnMount: false }),
  create: (body: ClientBody) => apiClient.post<ClientOrg>('/clients', body).then((r) => r.data),
  update: (id: string, body: ClientBody) => apiClient.put<ClientOrg>(`/clients/${id}`, body).then((r) => r.data),
  setActive: (id: string, active: boolean) =>
    apiClient.patch<ClientOrg>(`/clients/${id}/${active ? 'activate' : 'deactivate'}`).then((r) => r.data),
  setBrand: (id: string, form: FormData) =>
    apiClient.put<ClientOrg>(`/clients/${id}/brand`, form, { headers: { 'Content-Type': 'multipart/form-data' } }).then((r) => r.data),
}
