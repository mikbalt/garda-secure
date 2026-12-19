// API types — mirror docs/api.md and backend/internal/{model,repository,service}.
// Timestamps are RFC 3339 strings (UTC); dates are site-local "YYYY-MM-DD".
import type { ComplianceCounts } from './patrol'
import type {
  Checkpoint,
  DailyAttendanceRow,
  FlagRow,
  Incident,
  IncidentAmendment,
  MonthlyRecapTotals,
  PayrollLine,
  Photo,
  RecordCheck,
  ScorecardTargets,
  SessionProgress,
  ShiftTemplate,
  SiteConfig,
} from './generated'

export * from './people'

// Generated from the Go structs of the same name (TAQ-104); listed one by one so
// a same-named UI type is never shadowed.
export type {
  AttendanceRecord,
  Backup,
  Checkpoint,
  CheckpointProgress,
  ClientOrg,
  DailyAttendanceRow,
  DailyCount,
  DashboardSummary,
  DefectReport,
  Device,
  FlagRow,
  Guard,
  Incident,
  IncidentAmendment,
  MonthlyRecapRow,
  MonthlyRecapTotals,
  NotificationRule,
  PatrolSession,
  PayrollExportTemplate,
  PayrollLine,
  PayrollRule,
  Photo,
  RecapCounts,
  RecordCheck,
  ScorecardTargets,
  SessionProgress,
  Shift,
  ShiftTemplate,
  Site,
  SiteConfig,
  SiteOverview,
  SosAlert,
  VisitorLog,
} from './generated'

// ── Identity ─────────────────────────────────────────────────────────────────

export interface Me {
  subject: string
  username: string
  realm: string
  client_id: string
  roles: string[]
  /** Allowed sites of a site-scoped user (D-042); empty = whole realm. */
  sites?: string[]
  sites_restricted?: boolean
  /** False on an install without VENDOR_REALM: no client companies, no branding (D-140). */
  branding_enabled?: boolean
  /** Client users only: the brand of the one client all their sites belong to. */
  brand?: ClientBrandInfo
}

export interface ClientBrandInfo {
  name: string
  /** #RRGGBB */
  primary_hex?: string | null
  /** Pre-signed, 15 min. */
  logo_url?: string
}

// ── Payroll rules (TAQ-33 PR 1, D-133) ──────────────────────────────────────

export type PayrollRuleKind =
  | 'overtime_daily'
  | 'night_diff'
  | 'shift_allowance'

// ── Payroll recap + override (TAQ-33 PR 2/3, D-134/D-135) ───────────────────

export type PayrollTotals = Omit<PayrollLine, 'guard_id' | 'site_id'> & { guards: number }

export interface PayrollMonthly {
  site_id: string
  period: string
  lines: PayrollLine[]
  totals: PayrollTotals
  recap_run_id: string
  rule_set_hash: string
  /** The lines are an admin correction, not computed (D-135). */
  overridden: boolean
}

/** Answer of POST /reports/payroll/override. */
export interface PayrollOverride {
  recap_run_id: string
  new_totals_hash: string
  override_id: string
}

// ── Sites ────────────────────────────────────────────────────────────────────

export interface SiteInput {
  name: string
  client_id?: string | null
  /** Client company (TAQ-25); only honoured on POST and only by an unrestricted vendor admin. */
  client_org_id?: string | null
  address?: string | null
  timezone: string
  config_json: SiteConfig
}

/** Preview of what grouping a dedicated realm would yield (GET /clients/preview). */
export interface ClientRealmPreview {
  realm: string
  assigned: boolean
  site_count: number
}

// ── Guards & devices ─────────────────────────────────────────────────────────

export type GuardRole = 'guard' | 'supervisor'
export type ActiveStatus = 'active' | 'inactive'

export interface GuardInput {
  name: string
  employee_id?: string | null
  site_id?: string | null
  role: GuardRole
  status: ActiveStatus
  keycloak_user_id?: string | null
  /** Extra locations, saved with the rest; omitted leaves them as they are. */
  site_ids?: string[]
}

export type DeviceStatus = 'pending' | 'active' | 'revoked'

// ── Schedules ────────────────────────────────────────────────────────────────

export interface ShiftTemplateInput {
  site_id?: string
  guard_id: string
  start_time: string
  end_time: string
  weekdays: number[]
  valid_from: string
  valid_until?: string | null
  active: boolean
}

export interface ShiftTemplateResult {
  template: ShiftTemplate
  generated_shifts: number
  /** Days left out because the guard has another shift then. */
  skipped_shifts: number
}

// ── Attendance ───────────────────────────────────────────────────────────────

export type AttendanceStatus = 'present' | 'late' | 'absent'
export type DailyStatus = AttendanceStatus | 'pending'

export interface DailyAttendance {
  site_id: string
  date: string
  rows: DailyAttendanceRow[]
}

// ── Patrol ───────────────────────────────────────────────────────────────────

export interface PatrolRoute {
  id: string
  site_id: string
  name: string
  checkpoints: Checkpoint[]
  active: boolean
  created_at: string
}

export interface CheckpointInput {
  id?: string
  name: string
  qr_code?: string
  sla_minutes?: number | null
  order_index: number
  floorplan_id?: string
  plan_x?: number
  plan_y?: number
}

export interface RouteInput {
  site_id?: string
  name: string
  active: boolean
  checkpoints: CheckpointInput[]
}

export type SessionStatus = 'in_progress' | 'completed' | 'abandoned'
export type CheckpointStatus = 'on_time' | 'late' | 'overdue' | 'missed' | 'pending'

export interface LivePatrol {
  guard_name: string
  /** Latest scan of the session. */
  last_scan_at?: string | null
  progress: SessionProgress
}

export interface SessionSummary {
  session_id: string
  route_id: string
  route_name: string
  guard_id: string
  guard_name: string
  started_at: string
  ended_at?: string
  status: SessionStatus
  total_checkpoints: number
  scanned_count: number
  sla_breaches: number
  completion_pct: number
  /** Scans with plausibility flags. */
  flagged_scans?: number
  /** Session flags (e.g. guard_unverified). */
  flags?: string[]
  /** Scheduled patrol the session satisfied (D-038); null = unscheduled. */
  expectation_id?: string | null
  due_at?: string | null
  late_start?: boolean
}

// ── Incidents, SOS, defects, visitors ────────────────────────────────────────

export type Severity = 'low' | 'medium' | 'high' | 'critical'
export type WorkflowStatus = 'open' | 'in_progress' | 'resolved'

/** Chain check of one record (D-086); `state` of the view is the worst of its records. */
export type ChainState = 'signed' | 'unsigned' | 'mismatch' | 'no_entry' | 'not_checked'

export interface RecordChainView {
  state: ChainState
  /** `pinned`: the server has signer key pins configured outside the database. */
  trust: 'pinned' | 'unverified_trust'
  checked_at: string
  record: RecordCheck
  amendments: RecordCheck[]
}

export interface IncidentDetail {
  incident: Incident
  guard_name: string
  amendments: IncidentAmendment[]
  photos: Photo[]
}

// ── Reports & dashboard ──────────────────────────────────────────────────────

export interface GuardKpiRow {
  guard_id: string
  guard_name: string
  attendance_rate_pct: number
  on_time_rate_pct: number
  patrol_completion_pct: number
  incidents_filed: number
  sla_breaches: number
  /** Scheduled patrols due in the range that the guard's sessions satisfied (D-038). */
  scheduled_patrols?: number
  /** Share started within the grace period; null when none. */
  schedule_compliance_pct?: number | null
}

export interface RowsReport<T> {
  site_id: string
  rows: T[]
  date?: string
  month?: string
  /** Monthly recap: the site's schedule compliance totals of the month. */
  patrol_compliance?: ComplianceCounts
  /** Monthly recap: the rows summed over the site. */
  totals?: MonthlyRecapTotals
}

// ── Administration ───────────────────────────────────────────────────────────

export type Channel = string

export interface EventTypes {
  event_types: string[]
  channels: Channel[]
}

export type DeliveryStatus = 'queued' | 'sent' | 'failed'

export interface NotificationLogEntry {
  id: string
  site_id?: string
  event_type: string
  channel: Channel
  recipient: string
  subject: string
  body: string
  status: DeliveryStatus
  attempts: number
  last_error?: string
  created_at: string
  sent_at?: string
}

export interface ChannelSettings {
  smtp: { host: string; port: string; user: string; password: string; from: string }
  whatsapp: {
    api_url: string
    token: string
    phone_number_id: string
    template_name: string
    template_lang: string
  }
}

export type BackupStatus = 'pending' | 'running' | 'succeeded' | 'failed'

export type BackupHealth = 'ok' | 'stale' | 'failed' | 'none'

/**
 * Terminal states of the host-agent update state machine (D-114 §2.1.5, D-118).
 * An SSE line carrying any of these ends the stream.
 */
export type SystemUpdateTerminalState = 'applied' | 'rolled_back' | 'failed_pull' | 'failed_verify' | 'failed_backup' | 'needs_human'

/** Progress states the agent emits before a terminal one (D-114 §2.1.5). */
export type SystemUpdateProgressState = 'planned' | 'pulling' | 'verifying' | 'backing_up' | 'applying' | 'rolling_back' | 'update_in_progress'

export type SystemUpdateState = SystemUpdateProgressState | SystemUpdateTerminalState

/** One line of the agent's `results/<id>.jsonl` stream. Only `state` is required. */
export interface SystemUpdateEvent {
  state: SystemUpdateState
  message?: string
  at?: string
  target?: string
  /** Signer identity of a successful `verifying` line (TAQ-70 / D-115). */
  signer?: string
}

/** POST /system/update/plan response (D-118). */
export interface SystemUpdatePlan {
  request_id: string
}

/** POST /system/update/apply response (D-118). */
export interface SystemUpdateApply {
  request_id: string
}

/** GET /system/status (platform-admin, TAQ-37). A missing field is unknown. */
export interface SystemStatus {
  version: { running?: string }
  update: {
    state: 'current' | 'available' | 'unknown'
    reason?: 'unreleased_build' | 'no_release' | 'unreachable' | 'disabled'
    latest?: string
    checked_at?: string
  }
  backup: { state: BackupHealth; last_success_at?: string; size_bytes?: number; includes_login_db: boolean; last_failure_at?: string }
  offsite: { state: BackupHealth | 'unknown'; last_success_at?: string; check_state: 'ok' | 'stale' | 'failed' | 'unknown'; check_last_success_at?: string }
}

/** Install-wide operations alert recipient (platform-admin, D-027). */
export interface OpsRule {
  id: string
  event_type: string
  channel: Channel
  recipient: string
  enabled: boolean
  created_by?: string
  created_at: string
}

/** One row of GET /audit (append-only audit log of the realm). */
export interface AuditRow {
  id: string
  user_id: string
  realm?: string
  actor?: string
  guard_id?: string
  roles: string[]
  action: string
  method?: string
  route?: string
  resource_type?: string
  resource_id?: string
  params?: Record<string, unknown>
  request_id?: string
  /** Redacted JSON body of the request (staff writes). */
  summary?: unknown
  before?: unknown
  after?: unknown
  ip: string
  user_agent: string
  status_code: number
  created_at: string
}

export interface AuditPage {
  rows: AuditRow[]
  limit: number
  offset: number
  has_more: boolean
}

export type ExportKind = 'bundle' | 'proof_pack' | 'scheduled' | 'payroll' | 'share_whatsapp'

/** One row of the export audit (GET /sites/:id/chain/exports, D-075): who took what out, never the content. */
export interface ExportAuditRow {
  id: number
  created_at: string
  site_id: string
  actor: string
  kind: ExportKind
  range_from: string
  /** Exclusive. */
  range_to: string
  bytes: number
  result: 'ok' | 'too_large' | 'failed'
  /** signed, reused, stored, unreachable, refused, not_configured (or empty). */
  signing: string
  detail: string
}

export interface ExportAuditPage {
  rows: ExportAuditRow[]
  limit: number
  offset: number
  has_more: boolean
}

export * from './patrol'

/** Kinds of records that carry plausibility flags (GET /flags). */
export type FlagKind = 'attendance' | 'scan' | 'session' | 'incident' | 'sos' | 'defect' | 'visitor'

export interface FlagPage {
  rows: FlagRow[]
  limit: number
  offset: number
  has_more: boolean
}

export interface ScorecardMetrics extends ScorecardTargets {
  patrol_sessions: number
  scheduled_patrols: number
  shifts: number
  sla_breaches: number
  sos_alerts: number
  sos_acknowledged: number
}

export interface ScorecardPeriods {
  current: ScorecardMetrics
  previous: ScorecardMetrics
}

export interface ScorecardSite extends ScorecardPeriods {
  site_id: string
  site_name: string
}

export interface Scorecard {
  site_id: string
  month: string
  previous_month: string
  client: { id: string; name: string } | null
  targets: ScorecardTargets
  can_edit_targets: boolean
  total: ScorecardPeriods
  sites: ScorecardSite[]
}
