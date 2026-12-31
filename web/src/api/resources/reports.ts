import { queryOptions } from '@tanstack/react-query'
import apiClient, { apiGet, type fetchFile } from '../client'
import { apiGetPage } from '../paging'
import type {
  ComplianceReport,
  DailyAttendance,
  ExportAuditPage,
  GuardKpiRow,
  Incident,
  MonthlyRecapRow,
  Timesheet,
  RowsReport,
  Scorecard,
  ScorecardTargets,
  SessionSummary,
} from '../../types'

/** Path, parameters and fallback name of a file download, as for fetchFile / downloadFile. */
export type FileRequest = Parameters<typeof fetchFile>

/** Report endpoints that serve both the JSON on screen and the Excel / CSV / PDF download (D-045). */
export const reportPaths = {
  daily: '/reports/attendance/daily',
  monthly: '/reports/attendance/monthly',
  patrol: '/reports/patrol/sessions',
  compliance: '/reports/patrol-compliance',
  incidents: '/reports/incidents',
  kpi: '/reports/guards/kpi',
} as const

/** Filters of the incident log; site_id is part of them. Dates are site-local. */
export type IncidentReportParams = {
  site_id: string
  from: string
  to: string
  type: string
  severity: string
  status: string
}

/** JSON incident rows shown on screen (the API maximum); downloads always contain every row. */
const INCIDENT_SCREEN_LIMIT = 1000

// Each report keeps its own root (K1): report-daily, report-monthly, ...
export const reports = {
  daily: (siteId: string, date: string) =>
    queryOptions({
      queryKey: ['report-daily', siteId, date] as const,
      queryFn: () => apiGet<DailyAttendance>(reportPaths.daily, { site_id: siteId, date }),
    }),
  monthly: (siteId: string, month: string) =>
    queryOptions({
      queryKey: ['report-monthly', siteId, month] as const,
      queryFn: () => apiGet<RowsReport<MonthlyRecapRow>>(reportPaths.monthly, { site_id: siteId, month }),
    }),
  patrol: (siteId: string, from: string, to: string) =>
    queryOptions({
      queryKey: ['report-patrol', siteId, from, to] as const,
      queryFn: () => apiGet<RowsReport<SessionSummary>>(reportPaths.patrol, { site_id: siteId, from, to }),
    }),
  compliance: (siteId: string, from: string, to: string) =>
    queryOptions({
      queryKey: ['report-compliance', siteId, from, to] as const,
      queryFn: () => apiGet<ComplianceReport>(reportPaths.compliance, { site_id: siteId, from, to }),
    }),
  incidents: (params: IncidentReportParams) =>
    queryOptions({
      queryKey: ['report-incidents', params.site_id, params] as const,
      queryFn: () => apiGetPage<Incident>(reportPaths.incidents, { ...params, limit: INCIDENT_SCREEN_LIMIT }),
    }),
  kpi: (siteId: string, from: string, to: string) =>
    queryOptions({
      queryKey: ['report-kpi', siteId, from, to] as const,
      queryFn: () => apiGet<RowsReport<GuardKpiRow>>(reportPaths.kpi, { site_id: siteId, from, to }),
    }),
}

export const scorecard = {
  key: ['report-scorecard'] as const,
  month: (siteId: string, month: string) =>
    queryOptions({
      queryKey: [...scorecard.key, siteId, month] as const,
      queryFn: () => apiGet<Scorecard>('/reports/scorecard', { site_id: siteId, month }),
    }),
  /** Replaces the targets of the site's client; an omitted or null target is unset. */
  setTargets: (siteId: string, body: Partial<ScorecardTargets>) =>
    apiClient.put<{ site_id: string; targets: ScorecardTargets }>('/reports/scorecard/targets', body, { params: { site_id: siteId } }).then((r) => r.data),
}

/** Every shift of a period with its clock-in, clock-out and hours: the "Rekap jam kerja" (D-190). */
export const timesheet = {
  key: ['report-timesheet'] as const,
  range: (siteId: string, from: string, to: string) =>
    queryOptions({
      queryKey: [...timesheet.key, siteId, from, to] as const,
      queryFn: () => apiGet<Timesheet>('/reports/attendance/timesheet', { site_id: siteId, from, to }),
    }),
}

/** Filter of the export audit. Moved from ExportAuditReport. */
export interface ExportAuditFilter {
  actor: string
  kind: string
  system: boolean
}

export const exportAudit = {
  key: ['export-audit'] as const,
  pageSize: 50,
  page: (siteId: string, filter: ExportAuditFilter, offset: number) =>
    queryOptions({
      queryKey: [...exportAudit.key, siteId, filter, offset] as const,
      queryFn: () =>
        apiGet<ExportAuditPage>(`/sites/${siteId}/chain/exports`, {
          actor: filter.actor.trim(),
          kind: filter.kind,
          include_system: filter.system ? 'true' : undefined,
          limit: exportAudit.pageSize,
          offset,
        }),
    }),
}

/** Body of POST /reports/share-audit (D-138); the dates are site-local and inclusive. */
export interface ShareAuditBody {
  site_id: string
  report: 'daily' | 'monthly' | 'patrol' | 'compliance' | 'incidents' | 'kpi' | 'proofpack' | 'payroll'
  from: string
  to: string
}

/** A report file fetched to hand to the share sheet (D-138). */
export const shareFile = {
  key: ['share-file'] as const,
  /** Key of the fetched file; the caller fetches it with fetchFile and its own error handling. */
  of: (request: FileRequest) => [...shareFile.key, ...request] as const,
  /** Records the share before the file leaves; no row, no share. */
  audit: (body: ShareAuditBody) => apiClient.post<void>('/reports/share-audit', body).then((r) => r.data),
}
