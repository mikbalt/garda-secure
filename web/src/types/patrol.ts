// Patrol schedules, floor plans, schedule compliance, notification channels
// and paged lists (D-037, D-038, D-045, D-047, D-048) — mirror docs/api.md.

import type { ComplianceCounts, ComplianceRow } from './generated'

export type { ComplianceCounts, ComplianceRow, Floorplan } from './generated'

/** One schedule window of a route (GET/PUT /patrol/routes/:id/schedules). */
export interface RouteSchedule {
  id?: string
  route_id?: string
  /** 1 = Monday … 7 = Sunday (the day the window starts). */
  weekdays: number[]
  /** "HH:MM", site-local. */
  start_time: string
  end_time?: string | null
  /** null = one patrol at start_time. */
  every_minutes?: number | null
  grace_minutes: number
  active: boolean
  created_at?: string
  updated_at?: string
}

export interface RouteSchedules {
  route_id: string
  schedules: RouteSchedule[]
  generated_expectations?: number
}

export interface ComplianceReport {
  site_id: string
  from: string
  to: string
  rows: ComplianceRow[]
  totals: ComplianceCounts
}

/** GET /notifications/channels (D-047). */
export interface ChannelInfo {
  name: string
  configured: boolean
}

/** A page of a paged list (`X-Total-Count`, `X-Truncated`, D-045). */
export interface Page<T> {
  rows: T[]
  total: number
  truncated: boolean
  offset: number
}
