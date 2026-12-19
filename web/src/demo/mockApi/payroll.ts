/**
 * Demo API: payroll rules, the monthly recap, overrides and export templates (TAQ-33).
 */
import type { PayrollExportTemplate, PayrollLine, PayrollMonthly, PayrollOverride, PayrollRule } from '../../types'
import { csvBlob, xlsxBlob } from '../files'
import { iso, uid } from '../world'
import { HttpError, bad, byId, monthRange, now, on, requireRoles, siteOf, w } from './core'
import { monthly } from './domain'

// Payroll rules (TAQ-33 PR 1, D-133): one list per client; no stored client-side
// means an empty list, same as the backend.
on('GET', '/payroll/rules', ({ query }) => {
  const site = w.sites.find((s) => s.id === query.site_id)
  if (!site?.client_org_id) return []
  const rules = w.payrollRules ?? []
  return rules.filter((r) => r.client_id === site.client_org_id)
})
on('POST', '/payroll/rules', ({ body }) => {
  const b = body as Partial<PayrollRule> & { site_id?: string; scope?: 'client' | 'site' | 'guard_group' }
  const site = w.sites.find((s) => s.id === b.site_id)
  if (!site) throw { response: { status: 404, data: { error: 'not found' } } }
  if (!site.client_org_id) throw { response: { status: 400, data: { error: 'site has no client', code: 'site_without_client' } } }
  const scope = b.scope ?? 'client'
  const row: PayrollRule = {
    id: uid(),
    client_id: site.client_org_id,
    site_id: scope === 'site' ? site.id : undefined,
    guard_group_id: scope === 'guard_group' ? b.guard_group_id : undefined,
    rule_kind: b.rule_kind!,
    params: b.params!,
    valid_from: b.valid_from!,
    valid_to: b.valid_to ?? undefined,
    created_by: 'demo/admin',
    created_at: iso(now()),
  }
  ;(w.payrollRules ??= []).push(row)
  return row
})
on('PUT', '/payroll/rules/:id', ({ params, body }) => {
  const r = (w.payrollRules ?? []).find((x) => x.id === params.id)
  if (!r) throw { response: { status: 404, data: { error: 'not found' } } }
  const b = body as Partial<PayrollRule>
  return Object.assign(r, { params: b.params!, valid_from: b.valid_from!, valid_to: b.valid_to ?? undefined })
})
on('DELETE', '/payroll/rules/:id', ({ params }) => {
  w.payrollRules = (w.payrollRules ?? []).filter((r) => r.id !== params.id)
  return null
})
// Payroll recap + override (TAQ-33 PR 3, D-135). The demo locations have no
// client company; unlike the API, the recap is shown for them anyway. The sample
// shifts go back a week only, so an ended month without any gets 20 per guard.
function payrollMonthly(siteId: string, period: string): PayrollMonthly {
  const runId = `${siteId}:${period}`
  const corrected = w.payrollOverrides?.[runId]
  const line = (guard_id: string, shifts: number, hours: number): PayrollLine => ({
    guard_id, site_id: siteId, base_hours: Math.round(hours * 10) / 10, overtime_hours: 0, night_hours: 0, holiday_hours: 0,
    allowance_rupiah: shifts * 25_000, gross_rupiah: shifts * 25_000,
  })
  const range = monthRange(period)
  const worked = monthly(siteId, range)
  const lines =
    corrected ??
    (worked.length === 0 && range[1] <= now()
      ? w.guards.filter((g) => g.site_id === siteId && g.status === 'active').map((g) => line(g.id, 20, 160))
      : worked.map((r) => line(r.guard_id, r.present + r.late, r.total_hours)))
  const sum = (k: Exclude<keyof PayrollLine, 'guard_id' | 'site_id'>) => Math.round(lines.reduce((n, l) => n + l[k], 0) * 10) / 10
  return {
    site_id: siteId, period, lines, recap_run_id: runId, rule_set_hash: 'demo', overridden: !!corrected,
    totals: {
      guards: lines.length, base_hours: sum('base_hours'), overtime_hours: sum('overtime_hours'), night_hours: sum('night_hours'),
      holiday_hours: sum('holiday_hours'), allowance_rupiah: sum('allowance_rupiah'), gross_rupiah: sum('gross_rupiah'),
    },
  }
}
on('GET', '/reports/payroll/monthly', ({ query }) => {
  requireRoles('admin', 'supervisor', 'hr')
  return payrollMonthly(siteOf(query).id, query.period ?? '')
})
on('POST', '/reports/payroll/override', ({ body }): PayrollOverride => {
  requireRoles('admin')
  if (!String(body.reason ?? '').trim()) throw bad('reason_required', 'a reason is required')
  const runId = String(body.recap_run_id)
  ;(w.payrollOverrides ??= {})[runId] = body.after_lines as PayrollLine[]
  return { recap_run_id: runId, new_totals_hash: 'demo', override_id: uid() }
})
// Payroll vendor files (TAQ-33 PR 4, D-136): the bundled templates of migration 025, and one sample row for any template.
const bundledTemplate = (id: string, name: string, format: PayrollExportTemplate['format'], columns: Record<string, string>): PayrollExportTemplate => ({
  id, name, format, is_bundled: true, created_at: '2026-12-16T00:00:00Z',
  column_mapping: Object.entries(columns).map(([our_field, their_column]) => ({ our_field, their_column })),
})
const PAYROLL_TEMPLATES: PayrollExportTemplate[] = [
  bundledTemplate('0a25c5f0-0000-4000-8000-000000000001', 'Gadjian ringkasan bulanan', 'csv', {
    employee_id: 'NIK', guard_name: 'Nama Karyawan', base_hours: 'Jam Kerja', overtime_hours: 'Lembur (jam)',
    allowance_rupiah: 'Tunjangan (Rp)', gross_rupiah: 'Total Kotor (Rp)',
  }),
  bundledTemplate('0a25c5f0-0000-4000-8000-000000000002', 'Talenta monthly payroll', 'xlsx', {
    employee_id: 'Employee ID', guard_name: 'Name', base_hours: 'Base Hours', overtime_hours: 'Overtime Hours',
    night_hours: 'Night Hours', holiday_hours: 'Holiday Hours', allowance_rupiah: 'Allowance', gross_rupiah: 'Gross Pay',
  }),
]
const SAMPLE_ROW: Record<string, string | number> = { employee_id: 'EMP-001', guard_name: 'Budi Santoso', base_hours: 160, allowance_rupiah: 500_000, gross_rupiah: 500_000 }
const payrollTemplates = () => [...PAYROLL_TEMPLATES, ...(w.payrollTemplates ?? [])]
/** A client's own template by ID (D-137); the bundled ones never change. */
function ownTemplate(id?: string) {
  requireRoles('admin')
  const tmpl = byId(payrollTemplates(), id)
  if (tmpl.is_bundled) throw new HttpError(403, 'bundled_template_readonly', 'a bundled template cannot be changed')
  return tmpl
}
/** Name and columns of a template body, checked like the API. */
function templateBody(body: Record<string, unknown>, self?: PayrollExportTemplate): Pick<PayrollExportTemplate, 'name' | 'column_mapping'> {
  const name = String(body.name ?? '').trim()
  if (!name) throw bad('name_required', 'name is required')
  const column_mapping = ((body.column_mapping ?? []) as NonNullable<PayrollExportTemplate['column_mapping']>).map((c) => ({ ...c, their_column: c.their_column.trim() }))
  const labels = column_mapping.map((c) => c.their_column)
  if (labels.length === 0 || labels.includes('') || new Set(labels).size < labels.length) throw bad('template_columns_invalid', 'every column needs a name of its own')
  const clientId = self?.client_id ?? body.client_id
  if (w.payrollTemplates?.some((x) => x !== self && x.client_id === clientId && x.name === name)) throw new HttpError(409, 'duplicate', 'already exists')
  return { name, column_mapping }
}
on('GET', '/payroll/export-templates', ({ query }) => {
  requireRoles('admin', 'supervisor', 'hr')
  const client = siteOf(query).client_org_id
  return payrollTemplates().filter((x) => x.is_bundled || x.client_id === client)
})
on('GET', '/payroll/export-templates/:id', ({ params }) => {
  requireRoles('admin')
  return byId(payrollTemplates(), params.id)
})
on('POST', '/payroll/export-templates', ({ body }) => {
  requireRoles('admin')
  const row: PayrollExportTemplate = {
    ...templateBody(body), id: uid(), client_id: String(body.client_id), format: body.format as PayrollExportTemplate['format'],
    is_bundled: false, created_at: iso(now()),
  }
  ;(w.payrollTemplates ??= []).push(row)
  return row
})
on('PUT', '/payroll/export-templates/:id', ({ params, body }) => {
  const tmpl = ownTemplate(params.id)
  return Object.assign(tmpl, templateBody(body, tmpl))
})
on('DELETE', '/payroll/export-templates/:id', ({ params }) => {
  const tmpl = ownTemplate(params.id)
  w.payrollTemplates = w.payrollTemplates?.filter((x) => x !== tmpl)
  return null
})

on('GET', '/reports/payroll/export', ({ query }) => {
  requireRoles('admin', 'supervisor', 'hr')
  const tmpl = byId(payrollTemplates(), query.template_id)
  const header = (tmpl.column_mapping ?? []).map((c) => c.their_column)
  const rows = [(tmpl.column_mapping ?? []).map((c) => SAMPLE_ROW[c.our_field] ?? 0)]
  return Object.assign(tmpl.format === 'xlsx' ? xlsxBlob('Payroll', header, rows) : csvBlob(header, rows), { __file: `payroll-${query.period}.${tmpl.format}` })
})
