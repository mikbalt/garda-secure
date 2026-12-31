/** Settings buckets (D-192): each is a left-nav item; its pages are tabs inside. Order is nav order. */
export const BUCKETS = {
  locations: ['sites', 'devices'],
  alerts: ['rules', 'log', 'channels'],
  company: ['clients'],
  system: ['status', 'backups', 'ops', 'opslog', 'platform'],
} as const

export type BucketKey = keyof typeof BUCKETS
export type PageKey = (typeof BUCKETS)[BucketKey][number]

export const BUCKET_KEYS = Object.keys(BUCKETS) as BucketKey[]

export const bucketOf = (page: PageKey): BucketKey => BUCKET_KEYS.find((b) => (BUCKETS[b] as readonly string[]).includes(page))!

export const settingsPath = (page: PageKey) => `/settings/${bucketOf(page)}/${page}`

// Old `/settings?tab=` links (before D-192). Shipped in the release after
// quick-fix-2026-12-22; remove this map in the release after that one.
const LEGACY_TABS: Record<string, PageKey> = {
  sites: 'sites',
  devices: 'devices',
  rules: 'rules',
  log: 'log',
  channels: 'channels',
  clients: 'clients',
  system: 'status',
  backups: 'backups',
  ops: 'ops',
  opslog: 'opslog',
  platform: 'platform',
}

/** New URL for an old `/settings?tab=…` link (other parameters kept), or null when there is no `tab`. */
export function legacySettingsUrl(search: string): string | null {
  const q = new URLSearchParams(search)
  const tab = q.get('tab')
  if (tab === null) return null
  q.delete('tab')
  const page = Object.prototype.hasOwnProperty.call(LEGACY_TABS, tab) ? LEGACY_TABS[tab] : undefined
  const rest = q.toString()
  return (page ? settingsPath(page) : '/settings') + (rest ? `?${rest}` : '')
}
