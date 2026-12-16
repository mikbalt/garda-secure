import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { apiGet } from '../../api/client'
import { TableSkeleton } from '../../components/LoadingSkeleton'
import { Dot } from '../../components/ui/Badge'
import { EmptyState, ErrorState } from '../../components/ui/States'
import { Table, type Column } from '../../components/ui/Table'
import { useSite } from '../../context/site'
import { useI18n, type Key } from '../../i18n/context'
import { formatMonth } from '../reports/format'
import type { SiteOverview } from '../../types'

type Alert = 'open_incidents' | 'missed_patrols' | 'absent_guards'

/** What needs attention, and the page that shows it for one location. */
const ALERTS: { key: Alert; label: Key; to: string }[] = [
  { key: 'open_incidents', label: 'today.kpi.incidents', to: '/incidents' },
  { key: 'missed_patrols', label: 'ov.missed', to: '/reports?tab=compliance' },
  { key: 'absent_guards', label: 'ov.absent', to: '/attendance' },
]

const alerts = (s: SiteOverview) => ALERTS.reduce((n, a) => n + s[a.key], 0)

const LINK = 'font-medium text-gray-900 underline decoration-gray-400 underline-offset-4 hover:decoration-gray-900'

/** Every location the vendor's staff may see, the worst first (D-142). */
export default function Overview() {
  const { t, lang } = useI18n()
  const { setSiteId } = useSite()
  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['dashboard-sites'],
    queryFn: () => apiGet<SiteOverview[]>('/dashboard/sites'),
    refetchInterval: 30_000,
  })

  if (error) return <ErrorState error={error} onRetry={() => refetch()} />

  // Wrapped to their longest word, or nine columns do not fit a 1280 px screen.
  const head = (label: Key) => <span className="inline-block w-min whitespace-normal">{t(label)}</span>
  const count = (key: 'sla_breaches' | 'shifts_today' | 'active_patrols' | 'active_guards', label: Key): Column<SiteOverview> => ({
    key,
    header: head(label),
    numeric: true,
    cell: (s) => <span className="num">{s[key]}</span>,
  })
  const columns: Column<SiteOverview>[] = [
    {
      key: 'site',
      header: t('sc.location'),
      className: 'w-full min-w-32', // the counts keep their header's width, so they line up between clients
      cell: (s) => (
        <Link to="/" onClick={() => setSiteId(s.site_id)} className={LINK}>
          {s.site_name}
        </Link>
      ),
    },
    ...ALERTS.map(
      ({ key, label, to }): Column<SiteOverview> => ({
        key,
        header: head(label),
        numeric: true,
        cell: (s) =>
          s[key] === 0 ? (
            <span className="num text-gray-500">0</span>
          ) : (
            <Link to={to} onClick={() => setSiteId(s.site_id)} aria-label={`${t(label)}: ${s[key]} — ${s.site_name}`} className={`num ${LINK}`}>
              {s[key]}
            </Link>
          ),
      }),
    ),
    count('sla_breaches', 'pat.slaBreaches'),
    count('shifts_today', 'ov.shifts'),
    count('active_patrols', 'today.kpi.patrols'),
    count('active_guards', 'ov.guards'),
    {
      key: 'sealed',
      header: head('ov.sealed'),
      cell: (s) => <span className="whitespace-nowrap">{s.last_sealed_month ? formatMonth(s.last_sealed_month, lang) : '—'}</span>,
    },
  ]

  // Worst first; a client comes where its worst location does.
  const sites = [...(data ?? [])].sort((a, b) => alerts(b) - alerts(a) || a.site_name.localeCompare(b.site_name))
  const clients = [...new Set(sites.map((s) => s.client?.id))].map((id) => sites.filter((s) => s.client?.id === id))

  return (
    <>
      <div className="mb-4 flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <h1 className="text-2xl font-semibold tracking-tight text-gray-900">
          {t('nav.overview')}{' '}
          {data && <span className="ml-1 text-sm font-normal tracking-normal text-gray-500">{t('ov.sub', { n: sites.length })}</span>}
        </h1>
        <span className="inline-flex items-center gap-2 text-xs font-medium text-gray-600">
          <Dot tone="green" pulse />
          {t('today.live')}
        </span>
      </div>

      {isLoading ? (
        <TableSkeleton />
      ) : sites.length === 0 ? (
        <EmptyState message={t('ov.empty')} />
      ) : (
        <>
          <dl className="mb-6 grid grid-cols-3 divide-x divide-gray-200 border border-gray-200 bg-surface">
            {ALERTS.map(({ key, label }) => (
              <div key={key} className="flex flex-col justify-between px-4 py-3.5 sm:px-5">
                <dt className="text-sm font-medium text-gray-600">{t(label)}</dt>
                <dd className="num mt-1 text-3xl font-medium text-gray-900">{sites.reduce((n, s) => n + s[key], 0)}</dd>
              </div>
            ))}
          </dl>
          <div className="space-y-6">
            {clients.map((rows) => {
              const name = rows[0].client?.name ?? t('sc.noClient')
              return (
                <section key={rows[0].client?.id ?? ''}>
                  {clients.length > 1 && <h2 className="mb-2 text-[15px] font-semibold text-gray-900">{name}</h2>}
                  <Table columns={columns} rows={rows} rowKey={(s) => s.site_id} caption={clients.length > 1 ? name : t('nav.overview')} />
                </section>
              )
            })}
          </div>
        </>
      )}
    </>
  )
}
