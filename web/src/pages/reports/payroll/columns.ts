import type { Key } from '../../../i18n/context'
import type { PayrollLine } from '../../../types'

/** The figures of a payroll line, in the order the report and the override show them. */
export const FIGURES: { key: Exclude<keyof PayrollLine, 'guard_id' | 'site_id'>; label: Key; digits: 0 | 1 }[] = [
  { key: 'base_hours', label: 'payroll.report.baseHours', digits: 1 },
  { key: 'overtime_hours', label: 'payroll.report.overtimeHours', digits: 1 },
  { key: 'night_hours', label: 'payroll.report.nightHours', digits: 1 },
  { key: 'holiday_hours', label: 'payroll.report.holidayHours', digits: 1 },
  { key: 'allowance_rupiah', label: 'payroll.report.allowance', digits: 0 },
  { key: 'gross_rupiah', label: 'payroll.report.gross', digits: 0 },
]
