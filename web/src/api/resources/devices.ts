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

/** A new pair QR (D-194); `code` and `url` come in this answer only. */
export interface IssuedPairToken {
  id: string
  code: string
  url: string
  expires_at: string
}

export type PairState = 'open' | 'expired' | 'cancelled' | 'scanned' | 'approval_expired' | 'denied' | 'approved'

/** GET /pair-tokens/:id, polled by the issuer's modal every 2 s. */
export interface PairTokenStatus {
  id: string
  state: PairState
  expires_at: string
  device_label?: string
  approval_expires_at?: string
  device?: { kind: 'tablet'; id: string }
}

/** Pair a tablet by QR (D-195): issue, poll, Setujui / Tolak, close. */
export const pairTokens = {
  key: (id: string) => ['pair-tokens', id] as const,
  issue: (siteId: string) => apiClient.post<IssuedPairToken>('/pair-tokens', { scope: 'site', site_id: siteId }).then((r) => r.data),
  get: (id: string) => apiGet<PairTokenStatus>(`/pair-tokens/${id}`),
  approve: (id: string) => apiClient.post<PairTokenStatus>(`/pair-tokens/${id}/approve`).then((r) => r.data),
  deny: (id: string) => apiClient.post<PairTokenStatus>(`/pair-tokens/${id}/deny`).then((r) => r.data),
  cancel: (id: string) => apiClient.delete(`/pair-tokens/${id}`).then((r) => r.data),
}
