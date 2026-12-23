import { queryOptions } from '@tanstack/react-query'
import apiClient, { apiGet } from '../client'
import type { Device, DeviceStatus } from '../../types'

/** Body of PUT /devices/:id; `active` requires site_id. A tablet is active from its pairing (D-195). */
export interface DeviceBody {
  name: string
  site_id: string | null
  status: DeviceStatus
}

export const devices = {
  key: ['devices'] as const,
  list: () => queryOptions({ queryKey: devices.key, queryFn: () => apiGet<Device[]>('/devices') }),
  update: (id: string, body: DeviceBody) => apiClient.put<Device>(`/devices/${id}`, body).then((r) => r.data),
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
  device?: { kind: 'tablet' | 'phone'; id: string }
}

/** Pair a tablet (D-195) or, with a guard, the guard's phone (D-196) by QR: issue, poll, Setujui / Tolak, close. */
export const pairTokens = {
  key: (id: string) => ['pair-tokens', id] as const,
  issue: (siteId: string, guardId?: string) =>
    apiClient
      .post<IssuedPairToken>('/pair-tokens', guardId ? { scope: 'guard', site_id: siteId, guard_id: guardId } : { scope: 'site', site_id: siteId })
      .then((r) => r.data),
  get: (id: string) => apiGet<PairTokenStatus>(`/pair-tokens/${id}`),
  approve: (id: string) => apiClient.post<PairTokenStatus>(`/pair-tokens/${id}/approve`).then((r) => r.data),
  deny: (id: string) => apiClient.post<PairTokenStatus>(`/pair-tokens/${id}/deny`).then((r) => r.data),
  cancel: (id: string) => apiClient.delete(`/pair-tokens/${id}`).then((r) => r.data),
}

/** A guard's own phone (GET /guards/:id/phones, D-196). */
export interface GuardPhone {
  id: string
  guard_id: string
  site_id: string
  label: string
  created_at: string
  last_seen_at: string | null
  expires_at: string
  revoked_at: string | null
  revoked_reason: 'supervisor' | 'replaced' | 'guard_deactivated' | null
}

/** List a guard's phones and "Lepas HP" (DELETE /guard-phones/:id). */
export const guardPhones = {
  key: (guardId: string) => ['guard-phones', guardId] as const,
  list: (guardId: string) => apiGet<GuardPhone[]>(`/guards/${guardId}/phones`),
  revoke: (id: string) => apiClient.delete(`/guard-phones/${id}`).then((r) => r.data),
}
