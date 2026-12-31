import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { CalendarX2, Clock4, Download } from 'lucide-react'
import { saveFile } from '../../../api/client'
import { timesheet } from '../../../api/resources/reports'
import { RequireSite } from '../../../components/RequireSite'
import { Badge, StatusBadge } from '../../../components/ui/Badge'
import { Button } from '../../../components/ui/Button'
import { PageHeader, Toolbar } from '../../../components/ui/States'
import { Table, type Column } from '../../../components/ui/Table'
import { useI18n } from '../../../i18n/context'
import { daysBetween, formatDay, formatNumber, formatTime, localDateOf, todayIn } from '../../../lib/time'
import { addMonths, monthEnd } from '../format'
import { RangePicker, ReportEmpty, type Range } from '../ReportKit'
import { timesheetCsv } from './csv'
import type { DailyAttendanceRow, Site } from '../../../types'

const MAX_DAYS = 62 // the API's limit

/** Hours per guard per shift for a period, and the same as a CSV for Excel (D-190). */
function TimesheetForSite({ site }: { site: Site }) {
  const { t, lang } = useI18n()
  const tz = site.timezone
  const today = todayIn(tz)
  const prev = addMonths(today.slice(0, 7), -1)
  const [range, setRange] = useState<Range>({ from: `${prev}-01`, to: monthEnd(prev) })
  const { from, to } = range
  const valid = !!from && !!to && from <= to && daysBetween(from, to) <= MAX_DAYS
  const { data, isLoading, error, refetch } = useQuery({ ...timesheet.range(site.id, from, to), enabled: valid })
  const rows = data?.rows ?? []

  const download = () =>
    saveFile(new File([timesheetCsv(rows, tz)], `rekap-jam-kerja-${from}-${to}.csv`, { type: 'text/csv' }))

  const columns: Column<DailyAttendanceRow>[] = [
    { key: 'guard', header: t('common.guard'), cell: (r) => <span className="font-medium text-gray-900">{r.guard_name}</span> },
    { key: 'date', header: t('common.date'), cell: (r) => <span className="whitespace-nowrap">{formatDay(localDateOf(r.shift_start, tz), lang)}</span> },
    { key: 'in', header: t('att.clockIn'), cell: (r) => <span className="tabular-nums">{formatTime(r.clock_in_at, tz)}</span> },
    { key: 'out', header: t('att.clockOut'), cell: (r) => <span className="tabular-nums">{formatTime(r.clock_out_at, tz)}</span> },
    { key: 'hours', header: t('common.hours'), numeric: true, cell: (r) => formatNumber(r.hours_worked, lang, 2) },
    {
      key: 'status',
      header: t('common.status'),
      cell: (r) => (r.status === 'pending' ? <Badge tone="gray" dot>{t('adm.rep.notIn')}</Badge> : <StatusBadge status={r.status} />),
    },
    { key: 'note', header: t('adm.rep.note'), cell: (r) => (r.override_reason ? <span className="text-xs text-gray-600">{r.override_reason}</span> : '') },
  ]

  return (
    <>
      <PageHeader icon={Clock4} title={t('nav.timesheet')} subtitle={t('ts.subtitle', { site: site.name })} />
      <Toolbar>
        <RangePicker value={range} onChange={setRange} today={today} />
        <Button variant="secondary" onClick={download} disabled={rows.length === 0}>
          <Download className="h-4 w-4" aria-hidden="true" />
          {t('ts.download')}
        </Button>
      </Toolbar>
      {!valid ? (
        <ReportEmpty icon={CalendarX2} title={t('ts.badRangeTitle')} message={t('rep.rangeTooLong', { n: MAX_DAYS })} />
      ) : data && rows.length === 0 ? (
        <ReportEmpty icon={CalendarX2} title={t('ts.emptyTitle')} message={t('ts.empty')} />
      ) : (
        <Table columns={columns} rows={rows} rowKey={(r) => r.shift_id} isLoading={isLoading} error={error} onRetry={() => refetch()} caption={t('nav.timesheet')} />
      )}
    </>
  )
}

export default function TimesheetReport() {
  return <RequireSite>{(site) => <TimesheetForSite key={site.id} site={site} />}</RequireSite>
}
