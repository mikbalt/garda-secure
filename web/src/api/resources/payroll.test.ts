import { describe, expect, it, vi } from 'vitest'
import { testResource } from '../../test/resourceCases'
import type { PayrollRuleBody } from './payroll'

vi.mock('../../keycloak', () => ({ login: vi.fn(), freshToken: async () => 'token' }))

const { default: apiClient } = await import('../client')
const { payrollRules, payrollTemplates } = await import('./payroll')

const rule: PayrollRuleBody = {
  site_id: 's1',
  scope: 'guard_group',
  guard_group_id: 'gg1',
  rule_kind: 'overtime_daily',
  params: { threshold_hours: 8, multiplier: 1.5 },
  valid_from: '2026-12-01',
}
const columns = [{ our_field: 'guard_name', their_column: 'Nama' }]

describe('payroll keys', () => {
  it.each([
    [['payroll-rules'], payrollRules.key],
    [['payroll-rules', 's1'], payrollRules.site('s1')],
    [['payroll-export-templates'], payrollTemplates.key],
    [['payroll-export-templates', 's1'], payrollTemplates.site('s1')],
  ])('%j', (want, key) => expect(key).toStrictEqual(want))
})

describe('payroll requests', () => {
  testResource(apiClient, [
    { name: 'payrollRules.list', query: () => payrollRules.list('s1'), key: ['payroll-rules', 's1'], method: 'GET', url: '/payroll/rules', params: { site_id: 's1' } },
    { name: 'payrollRules.create', call: () => payrollRules.create(rule), method: 'POST', url: '/payroll/rules', body: rule },
    { name: 'payrollRules.remove', call: () => payrollRules.remove('r1'), method: 'DELETE', url: '/payroll/rules/r1' },
    {
      name: 'payrollTemplates.list',
      query: () => payrollTemplates.list('s1'),
      key: ['payroll-export-templates', 's1'],
      method: 'GET',
      url: '/payroll/export-templates',
      params: { site_id: 's1' },
    },
    {
      name: 'payrollTemplates.create',
      call: () => payrollTemplates.create({ client_id: 'c1', name: 'Gadjian', format: 'csv', column_mapping: columns }),
      method: 'POST',
      url: '/payroll/export-templates',
      body: { client_id: 'c1', name: 'Gadjian', format: 'csv', column_mapping: columns },
    },
    {
      name: 'payrollTemplates.update',
      call: () => payrollTemplates.update('t1', { name: 'Gadjian', column_mapping: columns }),
      method: 'PUT',
      url: '/payroll/export-templates/t1',
      body: { name: 'Gadjian', column_mapping: columns },
    },
    { name: 'payrollTemplates.remove', call: () => payrollTemplates.remove('t1'), method: 'DELETE', url: '/payroll/export-templates/t1' },
  ])
})
