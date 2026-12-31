import type { DailyAttendanceRow } from '../../../types'
import { localDateOf, localTimeOf } from '../../../lib/time'

/**
 * "Rekap jam kerja" as a CSV for Indonesian Excel (D-190): `;` delimiter,
 * DD/MM/YYYY, HH:mm in the site's time zone, hours with a decimal comma and a
 * UTF-8 BOM. The file is Indonesian whatever the UI language: its header is a
 * contract with the owner's spreadsheet.
 */
const HEADER = ['pegawai', 'tanggal', 'jam_masuk', 'jam_keluar', 'jam_kerja', 'catatan']

/** A text cell Excel would run as a formula gets a leading quote, as the backend's export.SafeText does. */
const safe = (v: string) => (/^[=+\-@\t\r]/.test(v) ? `'${v}` : v)
const field = (v: string) => (/[;"\r\n]/.test(v) ? `"${v.replace(/"/g, '""')}"` : v)
const dmy = (iso: string, tz: string) => localDateOf(iso, tz).split('-').reverse().join('/')
const hours = (h: number) => h.toFixed(2).replace(/\.?0+$/, '').replace('.', ',')

function notes(r: DailyAttendanceRow): string {
  const out: string[] = []
  if (r.status === 'absent') out.push('Tidak hadir')
  if (r.status === 'late') out.push(r.late_minutes > 0 ? `Terlambat ${r.late_minutes} menit` : 'Terlambat')
  if (r.status === 'pending' && !r.clock_in_at) out.push('Belum absen masuk')
  if (r.clock_in_at && !r.clock_out_at) out.push('Belum absen pulang')
  if (r.early_out_minutes > 0) out.push(`Pulang cepat ${r.early_out_minutes} menit`)
  if (r.override_reason) out.push(`Koreksi admin: ${r.override_reason}`)
  return out.join(', ')
}

/** One line per shift, by guard then shift start; the day is the site-local day the shift starts. */
export function timesheetCsv(rows: DailyAttendanceRow[], tz: string): string {
  const sorted = [...rows].sort((a, b) => a.guard_name.localeCompare(b.guard_name, 'id') || a.shift_start.localeCompare(b.shift_start))
  const lines = sorted.map((r) =>
    [
      safe(r.guard_name),
      dmy(r.shift_start, tz),
      r.clock_in_at ? localTimeOf(r.clock_in_at, tz) : '',
      r.clock_out_at ? localTimeOf(r.clock_out_at, tz) : '',
      hours(r.hours_worked),
      safe(notes(r)),
    ]
      .map(field)
      .join(';'),
  )
  return '﻿' + [HEADER.join(';'), ...lines, ''].join('\r\n')
}
