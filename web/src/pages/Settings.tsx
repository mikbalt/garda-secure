import { useEffect, useRef } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Navigate, useLocation, useNavigate, useParams } from 'react-router-dom'
import { BellRing, Briefcase, Building2, ServerCog, Settings2, type LucideIcon } from 'lucide-react'
import { devices as devicesApi } from '../api/resources/devices'
import { notifications } from '../api/resources/notifications'
import { PageHeader } from '../components/ui/States'
import { MaybeTabPanel, Tabs } from '../components/ui/Tabs'
import { useAuth } from '../hooks/useAuth'
import { useMe } from '../hooks/useMe'
import { useI18n, type Key } from '../i18n/context'
import { SitesTab } from './settings/SitesTab'
import { ClientsTab } from './settings/ClientsTab'
import { DevicesTab } from './settings/DevicesTab'
import { RulesTab } from './settings/RulesTab'
import { ChannelsTab } from './settings/ChannelsTab'
import { LogTab } from './settings/LogTab'
import { BackupsTab } from './settings/BackupsTab'
import { SystemStatusTab } from './settings/SystemStatusTab'
import { OpsRulesTab } from './settings/OpsRulesTab'
import { PlatformInfo } from './settings/PlatformInfo'
import { BUCKET_KEYS, BUCKETS, bucketOf, legacySettingsUrl, settingsPath, type BucketKey, type PageKey } from './settings/ia'

/** Who sees a page: realm admin, platform-admin, or a realm admin without platform rights. */
type Audience = 'realm' | 'platform' | 'realmOnly'

interface Meta {
  icon: LucideIcon
  label: Key
  desc: Key
}

const BUCKET_META: Record<BucketKey, Meta> = {
  locations: { icon: Building2, label: 'adm.set.bucket.locations', desc: 'adm.set.bucket.locationsDesc' },
  alerts: { icon: BellRing, label: 'adm.set.bucket.alerts', desc: 'adm.set.bucket.alertsDesc' },
  company: { icon: Briefcase, label: 'adm.set.bucket.company', desc: 'adm.set.bucket.companyDesc' },
  system: { icon: ServerCog, label: 'adm.set.bucket.system', desc: 'adm.set.bucket.systemDesc' },
}

// Install-wide pages (D-025/D-032) are platform-admin only.
const PAGES: Record<PageKey, { label: Key; audience: Audience }> = {
  sites: { label: 'adm.set.sites', audience: 'realm' },
  devices: { label: 'adm.set.devices', audience: 'realm' },
  rules: { label: 'adm.set.rules', audience: 'realm' },
  log: { label: 'adm.set.log', audience: 'realm' },
  channels: { label: 'adm.set.channels', audience: 'platform' },
  clients: { label: 'adm.set.clients', audience: 'realm' },
  status: { label: 'sys.title', audience: 'platform' },
  backups: { label: 'adm.set.backups', audience: 'platform' },
  ops: { label: 'plat.opsRules', audience: 'platform' },
  opslog: { label: 'plat.opsLog', audience: 'platform' },
  platform: { label: 'plat.infoTitle', audience: 'realmOnly' },
}

const ALL_PAGES = BUCKET_KEYS.flatMap((b): readonly PageKey[] => BUCKETS[b])

type Badge = { n: number; tone: 'amber' | 'red' }

function CountBadge({ n, tone }: { n: number; tone: 'amber' | 'red' }) {
  if (!n) return null
  return (
    <span
      className={`min-w-[1.25rem] rounded-full px-1.5 py-px text-center text-[11px] font-semibold tabular-nums ${
        tone === 'amber' ? 'bg-amber-100 text-amber-800' : 'bg-red-100 text-red-700'
      }`}
    >
      {n}
    </span>
  )
}

function SettingsNav({ buckets, active, onChange, badge }: { buckets: BucketKey[]; active: BucketKey; onChange: (b: BucketKey) => void; badge: (b: BucketKey) => Badge | undefined }) {
  const { t } = useI18n()
  const pills = useRef<HTMLUListElement>(null)
  // Keep the selected pill visible on small screens.
  useEffect(() => {
    const ul = pills.current
    const el = ul?.querySelector<HTMLElement>('[aria-current="page"]')
    if (ul && el) ul.scrollLeft = el.parentElement!.offsetLeft - ul.offsetLeft - 16
  }, [active])
  return (
    <nav aria-label={t('set.title')} className="no-print">
      {/* Mobile / tablet: scrollable pills */}
      <ul ref={pills} className="-mx-4 mb-5 flex gap-2 overflow-x-auto px-4 pb-1 [scrollbar-width:none] sm:mx-0 sm:px-0 lg:hidden [&::-webkit-scrollbar]:hidden">
        {buckets.map((key) => {
          const m = BUCKET_META[key]
          const selected = key === active
          const b = badge(key)
          return (
            <li key={key} className="shrink-0">
              <button
                type="button"
                aria-current={selected ? 'page' : undefined}
                onClick={() => onChange(key)}
                className={`inline-flex h-9 items-center gap-2 rounded-full px-3.5 text-sm font-medium transition-colors focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 ${
                  selected ? 'bg-action text-action-fg shadow-sm' : 'bg-surface text-gray-700 ring-1 ring-inset ring-gray-200 hover:bg-gray-50'
                }`}
              >
                <m.icon className="h-4 w-4" aria-hidden="true" />
                {t(m.label)}
                {b && <CountBadge n={b.n} tone={b.tone} />}
              </button>
            </li>
          )
        })}
      </ul>

      {/* Desktop: vertical list with descriptions */}
      <ul className="sticky top-6 hidden space-y-1 lg:block">
        {buckets.map((key) => {
          const m = BUCKET_META[key]
          const selected = key === active
          const b = badge(key)
          return (
            <li key={key}>
              <button
                type="button"
                aria-current={selected ? 'page' : undefined}
                onClick={() => onChange(key)}
                className={`group flex w-full items-start gap-3 rounded-xl p-3 text-left transition-colors focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 ${
                  selected ? 'bg-surface shadow-card ring-1 ring-gray-200/80' : 'hover:bg-surface/70'
                }`}
              >
                <span
                  className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-lg transition-colors ${
                    selected ? 'bg-primary-50 text-primary-600 ring-1 ring-primary-100' : 'bg-gray-100 text-gray-500 group-hover:text-gray-700'
                  }`}
                >
                  <m.icon className="h-[18px] w-[18px]" aria-hidden="true" />
                </span>
                <span className="min-w-0 flex-1">
                  <span className="flex items-center justify-between gap-2">
                    <span className={`text-sm font-medium ${selected ? 'text-gray-900' : 'text-gray-700'}`}>{t(m.label)}</span>
                    {b && <CountBadge n={b.n} tone={b.tone} />}
                  </span>
                  <span className="mt-0.5 block text-xs leading-snug text-gray-600">{t(m.desc)}</span>
                </span>
              </button>
            </li>
          )
        })}
      </ul>
    </nav>
  )
}

export default function Settings() {
  const { t } = useI18n()
  const { can } = useAuth()
  const navigate = useNavigate()
  const { bucket, page } = useParams()
  const { search } = useLocation()
  const realm = can('manageRealmSettings')
  const platform = can('managePlatform')
  // Without VENDOR_REALM there are no client companies to list or brand (D-140).
  const clientsOff = useMe().data?.branding_enabled === false
  const visible = ALL_PAGES.filter((p) => {
    const a = PAGES[p].audience
    return (a === 'realm' ? realm : a === 'platform' ? platform : realm && !platform) && !(clientsOff && p === 'clients')
  })

  const devices = useQuery({ ...devicesApi.list(), refetchInterval: 60_000, enabled: realm })
  const failed = useQuery({ ...notifications.failed(false), refetchInterval: 60_000, enabled: realm })
  const opsFailed = useQuery({ ...notifications.failed(true), refetchInterval: 60_000, enabled: platform })
  const badges: Partial<Record<PageKey, Badge>> = {
    devices: { n: (devices.data ?? []).filter((d) => d.status === 'pending').length, tone: 'amber' },
    log: { n: (failed.data ?? []).filter((l) => l.status === 'failed').length, tone: 'red' },
    opslog: { n: (opsFailed.data ?? []).filter((l) => l.status === 'failed').length, tone: 'red' },
  }

  const legacy = bucket ? null : legacySettingsUrl(search)
  if (legacy) return <Navigate to={legacy} replace />
  const active = visible.find((p) => p === page && bucketOf(p) === bucket)
  if (!active) {
    // A realm admin following a link to an install-wide page gets the explanation.
    const askedPlatform = ALL_PAGES.some((p) => p === page && PAGES[p].audience === 'platform')
    const to = askedPlatform && visible.includes('platform') ? 'platform' : (visible.find((p) => bucketOf(p) === bucket) ?? visible[0])
    return to ? <Navigate to={settingsPath(to) + search} replace /> : null
  }
  const activeBucket = bucketOf(active)
  const buckets = BUCKET_KEYS.filter((b) => visible.some((p) => bucketOf(p) === b))
  const pages = visible.filter((p) => bucketOf(p) === activeBucket)
  const go = (p: PageKey) => navigate(settingsPath(p), { replace: true })

  return (
    <div>
      <PageHeader icon={Settings2} title={t('set.title')} subtitle={t('adm.set.subtitle')} />
      <div className="lg:grid lg:grid-cols-[16.5rem_minmax(0,1fr)] lg:gap-8">
        <SettingsNav buckets={buckets} active={activeBucket} onChange={(b) => go(visible.find((p) => bucketOf(p) === b)!)} badge={(b) => BUCKETS[b].map((p) => badges[p]).find((x) => x?.n)} />
        <div className="min-w-0">
          {pages.length > 1 && (
            <div className="mb-5">
              <Tabs
                idBase="set"
                label={t(BUCKET_META[activeBucket].label)}
                active={active}
                onChange={go}
                tabs={pages.map((p) => ({ key: p, label: t(PAGES[p].label), badge: badges[p]?.n, badgeTone: badges[p]?.tone === 'amber' ? 'neutral' : 'alert' }))}
              />
            </div>
          )}
          <MaybeTabPanel tabbed={pages.length > 1} idBase="set" active={active}>
            {active === 'sites' && <SitesTab />}
            {active === 'clients' && <ClientsTab />}
            {active === 'devices' && <DevicesTab />}
            {active === 'rules' && <RulesTab />}
            {active === 'log' && <LogTab />}
            {active === 'channels' && <ChannelsTab />}
            {active === 'ops' && <OpsRulesTab />}
            {active === 'opslog' && <LogTab mode="ops" />}
            {active === 'backups' && <BackupsTab />}
            {active === 'status' && <SystemStatusTab />}
            {active === 'platform' && <PlatformInfo />}
          </MaybeTabPanel>
        </div>
      </div>
    </div>
  )
}
