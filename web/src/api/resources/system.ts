import { queryOptions } from '@tanstack/react-query'
import apiClient, { apiGet } from '../client'
import type { Backup, SystemStatus, SystemUpdateApply, SystemUpdatePlan } from '../../types'

export const backups = {
  key: ['backups'] as const,
  list: () => queryOptions({ queryKey: backups.key, queryFn: () => apiGet<Backup[]>('/backups') }),
  create: () => apiClient.post<Backup>('/backups').then((r) => r.data),
}

/** Install-wide status and the web-driven update (TAQ-37, D-118); the update stream stays in api/updateStream.ts. */
export const system = {
  key: ['system-status'] as const,
  status: () => queryOptions({ queryKey: system.key, queryFn: () => apiGet<SystemStatus>('/system/status') }),
  planUpdate: (target: string) => apiClient.post<SystemUpdatePlan>('/system/update/plan', { target }).then((r) => r.data),
  applyUpdate: (requestId: string) =>
    apiClient.post<SystemUpdateApply>('/system/update/apply', { request_id: requestId }).then((r) => r.data),
}
