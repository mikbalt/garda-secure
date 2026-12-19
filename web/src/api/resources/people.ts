import { queryOptions } from '@tanstack/react-query'
import apiClient, { apiGet } from '../client'
import type {
  AttendanceHistory,
  AttendanceRecord,
  AttendanceStatus,
  DailyAttendance,
  DailyAttendanceRow,
  Guard,
  GuardInput,
  Shift,
  ShiftTemplate,
  ShiftTemplateInput,
  ShiftTemplateResult,
} from '../../types'

export const guards = {
  key: ['guards'] as const,
  site: (siteId: string) => [...guards.key, siteId] as const,
  /** 'all': every guard of the realm's sites. */
  list: (siteId: string | 'all') =>
    queryOptions({ queryKey: guards.site(siteId), queryFn: () => apiGet<Guard[]>('/guards', siteId === 'all' ? {} : { site_id: siteId }) }),
  create: (body: GuardInput) => apiClient.post<Guard>('/guards', body).then((r) => r.data),
  /** Full replace; omitted site_ids keeps the extra sites. */
  update: (id: string, body: GuardInput) => apiClient.put<Guard>(`/guards/${id}`, body).then((r) => r.data),
  setPin: (id: string, pin: string) => apiClient.put<{ has_pin: true }>(`/guards/${id}/pin`, { pin }).then((r) => r.data),
}

/** Body of PUT /shifts/:id (times RFC 3339); POST adds site_id. Moved from ShiftModal. */
export interface ShiftBody {
  guard_id: string
  start_time: string
  end_time: string
}

export const shifts = {
  key: ['shifts'] as const,
  site: (siteId: string) => [...shifts.key, siteId] as const,
  range: (siteId: string, from: string, to: string) =>
    queryOptions({ queryKey: [...shifts.site(siteId), from, to] as const, queryFn: () => apiGet<Shift[]>('/shifts', { site_id: siteId, from, to }) }),
  create: (body: ShiftBody & { site_id: string }) => apiClient.post<Shift>('/shifts', body).then((r) => r.data),
  update: (id: string, body: ShiftBody) => apiClient.put<Shift>(`/shifts/${id}`, body).then((r) => r.data),
  remove: (id: string) => apiClient.delete<void>(`/shifts/${id}`).then((r) => r.data),
}

export const shiftTemplates = {
  key: ['shift-templates'] as const,
  site: (siteId: string) => [...shiftTemplates.key, siteId] as const,
  list: (siteId: string) =>
    queryOptions({ queryKey: shiftTemplates.site(siteId), queryFn: () => apiGet<ShiftTemplate[]>('/shift-templates', { site_id: siteId }) }),
  create: (body: ShiftTemplateInput) => apiClient.post<ShiftTemplateResult>('/shift-templates', body).then((r) => r.data),
  update: (id: string, body: ShiftTemplateInput) => apiClient.put<ShiftTemplateResult>(`/shift-templates/${id}`, body).then((r) => r.data),
  remove: (id: string) => apiClient.delete<void>(`/shift-templates/${id}`).then((r) => r.data),
}

/** Body of PUT /attendance/shifts/:shiftId/override. Moved from attendance/OverrideModal. */
export interface OverrideBody {
  status: AttendanceStatus
  reason: string
  clock_in_at?: string
  clock_out_at?: string
}

export const attendanceDaily = {
  key: ['attendance-daily'] as const,
  site: (siteId: string) => [...attendanceDaily.key, siteId] as const,
  day: (siteId: string, date: string) =>
    queryOptions({ queryKey: [...attendanceDaily.site(siteId), date] as const, queryFn: () => apiGet<DailyAttendance>('/attendance/daily', { site_id: siteId, date }) }),
  override: (shiftId: string, body: OverrideBody) => apiClient.put<AttendanceRecord>(`/attendance/shifts/${shiftId}/override`, body).then((r) => r.data),
}

export const attendanceReview = {
  key: ['attendance-review'] as const,
  site: (siteId: string) => [...attendanceReview.key, siteId] as const,
  list: (siteId: string) =>
    queryOptions({ queryKey: attendanceReview.site(siteId), queryFn: () => apiGet<AttendanceRecord[]>('/attendance/review', { site_id: siteId }) }),
  mark: (id: string, body: { note?: string }) => apiClient.post<AttendanceRecord>(`/attendance/${id}/review`, body).then((r) => r.data),
}

/** Override history (F6), by record or, before one exists, by shift. */
export const attendanceHistory = {
  key: ['attendance-history'] as const,
  of: (row: Pick<DailyAttendanceRow, 'attendance_id' | 'shift_id'>) => {
    // One predicate picks both the key and the URL, so an empty attendance_id never shares a record's entry.
    const [kind, id] = row.attendance_id ? (['attendance', row.attendance_id] as const) : (['shift', row.shift_id] as const)
    return queryOptions({
      queryKey: [...attendanceHistory.key, kind, id] as const,
      queryFn: () => apiGet<AttendanceHistory>(kind === 'attendance' ? `/attendance/${id}/history` : `/attendance/shifts/${id}/history`),
    })
  },
}
