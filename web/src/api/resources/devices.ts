import { queryOptions } from '@tanstack/react-query'
import apiClient, { apiGet } from '../client'
import type { Device, DeviceAccount, DeviceAccountSecret, DeviceStatus } from '../../types'

/** Body of PUT /devices/:id; `active` requires site_id. */
export interface DeviceBody {
  name: string
  site_id: string | null
  status: DeviceStatus
}

export const devices = {
  key: ['devices'] as const,
  list: () => queryOptions({ queryKey: devices.key, queryFn: () => apiGet<Device[]>('/devices') }),
  update: (id: string, body: DeviceBody) => apiClient.put<Device>(`/devices/${id}`, body).then((r) => r.data),
  reset: (id: string) => apiClient.post<Device>(`/devices/${id}/reset`, {}).then((r) => r.data),
}

/** Keycloak accounts tablets sign in with (D-041). */
export const deviceAccounts = {
  key: ['device-accounts'] as const,
  list: () => queryOptions({ queryKey: deviceAccounts.key, queryFn: () => apiGet<DeviceAccount[]>('/device-accounts') }),
  create: (name: string) => apiClient.post<DeviceAccountSecret>('/device-accounts', { name }).then((r) => r.data),
  resetPassword: (id: string) => apiClient.post<DeviceAccountSecret>(`/device-accounts/${id}/reset-password`).then((r) => r.data),
  setEnabled: (id: string, enabled: boolean) => apiClient.put<DeviceAccount>(`/device-accounts/${id}`, { enabled }).then((r) => r.data),
}
