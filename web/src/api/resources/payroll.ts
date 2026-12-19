import { queryOptions } from '@tanstack/react-query'
import apiClient, { apiGet } from '../client'
import type { PayrollExportTemplate, PayrollRule, PayrollRuleKind } from '../../types'

/** Body of POST /payroll/rules; guard_group_id only for the guard_group scope. Moved from settings/PayrollTab. */
export interface PayrollRuleBody {
  site_id: string
  scope: 'client' | 'site' | 'guard_group'
  guard_group_id?: string
  rule_kind: PayrollRuleKind
  params: Record<string, number | string>
  valid_from: string
  valid_to?: string
}

export const payrollRules = {
  key: ['payroll-rules'] as const,
  site: (siteId: string) => [...payrollRules.key, siteId] as const,
  list: (siteId: string) =>
    queryOptions({ queryKey: payrollRules.site(siteId), queryFn: () => apiGet<PayrollRule[]>('/payroll/rules', { site_id: siteId }) }),
  create: (body: PayrollRuleBody) => apiClient.post<PayrollRule>('/payroll/rules', body).then((r) => r.data),
  remove: (id: string) => apiClient.delete<void>(`/payroll/rules/${id}`).then((r) => r.data),
}

/** Body of POST /payroll/export-templates; PUT sends only name and column_mapping (client and format stay). Moved from TemplateEditor. */
export interface PayrollTemplateBody {
  client_id: string
  name: string
  format: PayrollExportTemplate['format']
  column_mapping: NonNullable<PayrollExportTemplate['column_mapping']>
}

export const payrollTemplates = {
  key: ['payroll-export-templates'] as const,
  site: (siteId: string) => [...payrollTemplates.key, siteId] as const,
  /** Bundled templates first, then those of the site's client (D-137). */
  list: (siteId: string) =>
    queryOptions({
      queryKey: payrollTemplates.site(siteId),
      queryFn: () => apiGet<PayrollExportTemplate[]>('/payroll/export-templates', { site_id: siteId }),
    }),
  create: (body: PayrollTemplateBody) => apiClient.post<PayrollExportTemplate>('/payroll/export-templates', body).then((r) => r.data),
  update: (id: string, body: Pick<PayrollTemplateBody, 'name' | 'column_mapping'>) =>
    apiClient.put<PayrollExportTemplate>(`/payroll/export-templates/${id}`, body).then((r) => r.data),
  remove: (id: string) => apiClient.delete<void>(`/payroll/export-templates/${id}`).then((r) => r.data),
}
