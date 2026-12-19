import { queryOptions } from '@tanstack/react-query'
import apiClient, { apiGet } from '../client'
import type { Channel, ChannelInfo, ChannelSettings, EventTypes, NotificationLogEntry, NotificationRule, OpsRule } from '../../types'

/** Whose notifications: one site's (`siteId` '' = every site of the realm, log only), or the install-wide operations alerts (D-027). */
export type NotificationScope = { siteId: string } | { ops: true }

/** Body of POST /notifications/rules and /notifications/ops-rules; a site rule also gets its `site_id`. Moved from RuleBoard. */
export interface RuleBody {
  event_type: string
  channel: string
  recipient: string
}

const isOps = (s: NotificationScope): s is { ops: true } => 'ops' in s
const rulesPath = (s: NotificationScope) => (isOps(s) ? '/notifications/ops-rules' : '/notifications/rules')
const logPath = (s: NotificationScope) => (isOps(s) ? '/notifications/ops-log' : '/notifications/log')

/** Notification rules, event types, channel registry and delivery log (`/notifications/*`). Each key keeps the literal it replaced (K1). */
export const notifications = {
  rules: (s: NotificationScope) =>
    queryOptions({
      queryKey: isOps(s) ? ['ops-rules'] : ['rules', s.siteId],
      queryFn: () => apiGet<(NotificationRule | OpsRule)[]>(rulesPath(s), isOps(s) ? {} : { site_id: s.siteId }),
    }),
  addRule: (s: NotificationScope, body: RuleBody) =>
    apiClient.post<NotificationRule | OpsRule>(rulesPath(s), isOps(s) ? body : { site_id: s.siteId, ...body }).then((r) => r.data),
  setRuleEnabled: (s: NotificationScope, id: string, enabled: boolean) =>
    apiClient.put<NotificationRule | OpsRule>(`${rulesPath(s)}/${id}`, { enabled }).then((r) => r.data),
  deleteRule: (s: NotificationScope, id: string) => apiClient.delete(`${rulesPath(s)}/${id}`).then((r) => r.data),
  /** The event types and channels a rule may use. Static per install, so never stale (O1). */
  eventTypes: (s: NotificationScope) =>
    queryOptions({
      queryKey: [isOps(s) ? 'ops-event-types' : 'event-types'],
      queryFn: () => apiGet<EventTypes>(isOps(s) ? '/notifications/ops-event-types' : '/notifications/event-types'),
      staleTime: Infinity,
    }),
  /** Channel registry with set-up state (D-047, admin only). */
  channels: () => queryOptions({ queryKey: ['notification-channels'] as const, queryFn: () => apiGet<ChannelInfo[]>('/notifications/channels') }),
  /** Prefix of every log query of the scope, for invalidation. */
  logKey: (s: NotificationScope) => (isOps(s) ? (['ops-log'] as const) : (['notification-log'] as const)),
  /** The latest 200 deliveries. */
  log: (s: NotificationScope) =>
    queryOptions({
      queryKey: isOps(s) ? ['ops-log'] : ['notification-log', s.siteId],
      queryFn: () => apiGet<NotificationLogEntry[]>(logPath(s), isOps(s) ? { limit: 200 } : { site_id: s.siteId, limit: 200 }),
    }),
  /** The latest 200 failed deliveries of every site, or of the operations alerts (the Settings badges). */
  failed: (ops: boolean) => {
    const s: NotificationScope = ops ? { ops: true } : { siteId: '' }
    return queryOptions({
      queryKey: [...notifications.logKey(s), 'failed-count'],
      queryFn: () => apiGet<NotificationLogEntry[]>(logPath(s), { status: 'failed', limit: 200 }),
    })
  },
  retry: (s: NotificationScope, id: string) => apiClient.post(`${logPath(s)}/${id}/retry`).then((r) => r.data),
}

/** SMTP and WhatsApp settings, install-wide (D-005); secrets come back masked. */
export const channelSettings = {
  key: ['channels'] as const,
  get: () => queryOptions({ queryKey: channelSettings.key, queryFn: () => apiGet<ChannelSettings>('/settings/channels') }),
  /** PUT takes both channels: `part` gets the edited form values, the other keeps `current`. */
  save: (current: ChannelSettings, part: keyof ChannelSettings, values: Record<string, string>) =>
    apiClient.put<ChannelSettings>('/settings/channels', { ...current, [part]: values }).then((r) => r.data),
  test: (channel: Channel, recipient: string) => apiClient.post('/settings/channels/test', { channel, recipient }).then((r) => r.data),
}
