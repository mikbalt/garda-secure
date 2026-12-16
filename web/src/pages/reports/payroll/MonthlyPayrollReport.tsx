import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { CalendarX2, PencilLine, Wallet } from 'lucide-react'
import { apiGet } from '../../../api/client'
import { RequireSite } from '../../../components/RequireSite'
import { Button } from '../../../components/ui/Button'
import { Notice, PageHeader, Toolbar } from '../../../components/ui/States'
import { Table, type Column } from '../../../components/ui/Table'
import { useAuth } from '../../../hooks/useAuth'
import { useGuards } from '../../../hooks/useGuards'
import { useI18n } from '../../../i18n/context'
import { formatNumber, monthIn } from '../../../lib/time'
import { addMonths } from '../format'
import { MonthPicker, ReportEmpty } from '../ReportKit'
import { FIGURES } from './columns'
import { OverrideModal } from './OverrideModal'
import type { PayrollLine, PayrollMonthly, Site } from '../../../types'

function PayrollForSite({ site }: { site: Site }) {
  const { t, lang } = useI18n()
  const { can } = useAuth()
  const { guards } = useGuards(site.id)
  const current = monthIn(site.timezone)
  const [month, setMonth] = useState(addMonths(current, -1)) // the last month that has ended
  // The report as it was when the dialog opened: a refetch behind it must not
  // pair the admin's figures with a newer run.
  const [editing, setEditing] = useState<PayrollMonthly | null>(null)
  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['report-payroll', site.id, month],
    queryFn: () => apiGet<PayrollMonthly>('/reports/payroll/monthly', { site_id: site.id, period: month }),
    enabled: /^\d{4}-\d{2}$/.test(month),
  })

  const guardName = (id: string) => guards.find((g) => g.id === id)?.name ?? id
  const lines = data?.lines ?? []
  const ended = month < current

  const columns: Column<PayrollLine>[] = [
    { key: 'guard', header: t('common.guard'), cell: (l) => <span className="font-medium text-gray-900">{guardName(l.guard_id)}</span> },
    { key: 'site', header: t('sc.location'), cell: () => site.name },
    ...FIGURES.map((f) => ({ key: f.key, header: t(f.label), numeric: true, cell: (l: PayrollLine) => formatNumber(l[f.key], lang, f.digits) })),
  ]

  return (
    <>
      <PageHeader
        icon={Wallet}
        title={t('payroll.report.title')}
        subtitle={t('payroll.report.subtitle', { site: site.name })}
        actions={
          can('editPayrollOverride') && (
            <Button onClick={() => data && setEditing(data)} disabled={!ended || lines.length === 0}>
              <PencilLine className="h-4 w-4" aria-hidden="true" />
              {t('payroll.override.action')}
            </Button>
          )
        }
      />
      <Toolbar>
        <MonthPicker value={month} onChange={setMonth} current={current} />
      </Toolbar>
      {data?.overridden && <Notice>{t('payroll.report.overridden')}</Notice>}
      {lines.length > 0 && !ended && <Notice>{t('payroll.report.open')}</Notice>}
      {data && lines.length === 0 ? (
        <ReportEmpty icon={CalendarX2} title={t('payroll.report.emptyTitle')} message={t('payroll.report.empty')} />
      ) : (
        <Table
          columns={columns}
          rows={lines}
          rowKey={(l) => l.guard_id}
          isLoading={isLoading}
          error={error}
          onRetry={() => refetch()}
          caption={t('payroll.report.title')}
          footer={
            data && {
              guard: t('payroll.report.total', { n: data.totals.guards }),
              ...Object.fromEntries(FIGURES.map((f) => [f.key, formatNumber(data.totals[f.key], lang, f.digits)])),
            }
          }
        />
      )}
      {editing && <OverrideModal report={editing} guardName={guardName} onClose={() => setEditing(null)} />}
    </>
  )
}

export default function MonthlyPayrollReport() {
  return <RequireSite>{(site) => <PayrollForSite key={site.id} site={site} />}</RequireSite>
}
