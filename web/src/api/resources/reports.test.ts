import { describe, expect, it, vi } from 'vitest'
import { testResource } from '../../test/resourceCases'
import type { PayrollLine } from '../../types'

vi.mock('../../keycloak', () => ({ login: vi.fn(), freshToken: async () => 'token' }))

const { default: apiClient } = await import('../client')
const { exportAudit, payrollReport, reportPaths, reports, scorecard, shareFile } = await import('./reports')

const incidentParams = { site_id: 's1', from: '2026-12-01', to: '2026-12-07', type: 'theft', severity: '', status: 'open' }
const line: PayrollLine = { guard_id: 'g1', site_id: 's1', base_hours: 8, overtime_hours: 1, night_hours: 0, holiday_hours: 0, allowance_rupiah: 0, gross_rupiah: 100 }
const targets = { patrol_completion_pct: 95, schedule_compliance_pct: null, attendance_pct: 90, on_time_pct: null, sos_response_minutes: 5 }

describe('reports keys', () => {
  it.each([
    [['report-scorecard'], scorecard.key],
    [['report-payroll'], payrollReport.key],
    [['report-payroll', 's1'], payrollReport.site('s1')],
    [['export-audit'], exportAudit.key],
    [['share-file'], shareFile.key],
    [['share-file', '/x', { month: '2026-10' }, 'recap.csv'], shareFile.of(['/x', { month: '2026-10' }, 'recap.csv'])],
  ])('%j', (want, key) => expect(key).toStrictEqual(want))

  it('payroll export file: one request for download and share', () =>
    expect(payrollReport.exportFile('s1', '2026-11', { id: 't1', format: 'xlsx' })).toStrictEqual([
      '/reports/payroll/export',
      { site_id: 's1', period: '2026-11', template_id: 't1' },
      'payroll-2026-11.xlsx',
    ]))

  it('download paths', () =>
    expect(reportPaths).toStrictEqual({
      daily: '/reports/attendance/daily',
      monthly: '/reports/attendance/monthly',
      patrol: '/reports/patrol/sessions',
      compliance: '/reports/patrol-compliance',
      incidents: '/reports/incidents',
      kpi: '/reports/guards/kpi',
    }))
})

describe('reports requests', () => {
  testResource(apiClient, [
    {
      name: 'reports.daily',
      query: () => reports.daily('s1', '2026-12-01'),
      key: ['report-daily', 's1', '2026-12-01'],
      method: 'GET',
      url: '/reports/attendance/daily',
      params: { site_id: 's1', date: '2026-12-01' },
    },
    {
      name: 'reports.monthly',
      query: () => reports.monthly('s1', '2026-11'),
      key: ['report-monthly', 's1', '2026-11'],
      method: 'GET',
      url: '/reports/attendance/monthly',
      params: { site_id: 's1', month: '2026-11' },
    },
    {
      name: 'reports.patrol',
      query: () => reports.patrol('s1', '2026-12-01', '2026-12-07'),
      key: ['report-patrol', 's1', '2026-12-01', '2026-12-07'],
      method: 'GET',
      url: '/reports/patrol/sessions',
      params: { site_id: 's1', from: '2026-12-01', to: '2026-12-07' },
    },
    {
      name: 'reports.compliance',
      query: () => reports.compliance('s1', '2026-12-01', '2026-12-07'),
      key: ['report-compliance', 's1', '2026-12-01', '2026-12-07'],
      method: 'GET',
      url: '/reports/patrol-compliance',
      params: { site_id: 's1', from: '2026-12-01', to: '2026-12-07' },
    },
    {
      name: 'reports.incidents',
      query: () => reports.incidents(incidentParams),
      key: ['report-incidents', 's1', incidentParams],
      method: 'GET',
      url: '/reports/incidents',
      params: { site_id: 's1', from: '2026-12-01', to: '2026-12-07', type: 'theft', status: 'open', limit: '1000' },
      reply: { data: [{ id: 'i1' }], headers: { 'x-total-count': '1' } },
      result: { rows: [{ id: 'i1' }], total: 1, truncated: false, offset: 0 },
    },
    {
      name: 'reports.kpi',
      query: () => reports.kpi('s1', '2026-12-01', '2026-12-07'),
      key: ['report-kpi', 's1', '2026-12-01', '2026-12-07'],
      method: 'GET',
      url: '/reports/guards/kpi',
      params: { site_id: 's1', from: '2026-12-01', to: '2026-12-07' },
    },
    {
      name: 'scorecard.month',
      query: () => scorecard.month('s1', '2026-11'),
      key: ['report-scorecard', 's1', '2026-11'],
      method: 'GET',
      url: '/reports/scorecard',
      params: { site_id: 's1', month: '2026-11' },
    },
    {
      name: 'scorecard.setTargets',
      call: () => scorecard.setTargets('s1', targets),
      method: 'PUT',
      url: '/reports/scorecard/targets',
      params: { site_id: 's1' },
      body: targets,
    },
    {
      name: 'payrollReport.month',
      query: () => payrollReport.month('s1', '2026-11'),
      key: ['report-payroll', 's1', '2026-11'],
      method: 'GET',
      url: '/reports/payroll/monthly',
      params: { site_id: 's1', period: '2026-11' },
    },
    {
      name: 'payrollReport.override',
      call: () => payrollReport.override({ recap_run_id: 'run-1', reason: 'typo', after_lines: [line] }),
      method: 'POST',
      url: '/reports/payroll/override',
      body: { recap_run_id: 'run-1', reason: 'typo', after_lines: [line] },
    },
    {
      name: 'exportAudit.page',
      query: () => exportAudit.page('s1', { actor: ' ani ', kind: 'payroll', system: true }, 50),
      key: ['export-audit', 's1', { actor: ' ani ', kind: 'payroll', system: true }, 50],
      method: 'GET',
      url: '/sites/s1/chain/exports',
      params: { actor: 'ani', kind: 'payroll', include_system: 'true', limit: '50', offset: '50' },
    },
    {
      name: 'exportAudit.page (no system rows)',
      query: () => exportAudit.page('s1', { actor: '', kind: '', system: false }, 0),
      key: ['export-audit', 's1', { actor: '', kind: '', system: false }, 0],
      method: 'GET',
      url: '/sites/s1/chain/exports',
      params: { limit: '50', offset: '0' },
    },
    {
      name: 'shareFile.audit',
      call: () => shareFile.audit({ site_id: 's1', report: 'payroll', from: '2026-11-01', to: '2026-11-30' }),
      method: 'POST',
      url: '/reports/share-audit',
      body: { site_id: 's1', report: 'payroll', from: '2026-11-01', to: '2026-11-30' },
    },
  ])
})
