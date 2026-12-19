import { queryOptions } from '@tanstack/react-query'
import apiClient, { apiGet } from '../client'
import type { CreatePushSubscription, PushConfig, PushPreferences, PushSubscriptionRow, PushTestResult } from '../../types/push'

/** Web push of the signed-in user (`/push/*`). Moved from hooks/usePush (PUSH_KEYS) and lib/push (pushApi). */
export const pushApi = {
  key: ['push'] as const,
  /** This browser's own subscription (lib/push `browserPushInfo`): a browser read, not an API call. */
  browserKey: ['push', 'browser'] as const,
  /** Mutation key of saving the preferences, so a save can tell whether another one is still running. */
  savePreferencesKey: ['push', 'preferences', 'save'] as const,
  config: () => queryOptions({ queryKey: [...pushApi.key, 'config'] as const, queryFn: () => apiGet<PushConfig>('/push/config') }),
  subscriptions: () => queryOptions({ queryKey: [...pushApi.key, 'subscriptions'] as const, queryFn: () => pushApi.list() }),
  preferences: () => queryOptions({ queryKey: [...pushApi.key, 'preferences'] as const, queryFn: () => apiGet<PushPreferences>('/push/preferences') }),
  list: async () => {
    const rows = await apiGet<unknown>('/push/subscriptions')
    return Array.isArray(rows) ? (rows as PushSubscriptionRow[]) : []
  },
  create: (body: CreatePushSubscription) => apiClient.post<{ id: string }>('/push/subscriptions', body).then((r) => r.data),
  remove: (id: string) => apiClient.delete<void>(`/push/subscriptions/${encodeURIComponent(id)}`).then((r) => r.data),
  savePreferences: (events: Record<string, boolean>) => apiClient.put<PushPreferences>('/push/preferences', { events }).then((r) => r.data),
  test: (lang: string) => apiClient.post<PushTestResult>('/push/test', { lang }).then((r) => r.data),
}
