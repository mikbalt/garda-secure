---
status: Superseded
date: 2026-12-16
supersedes: []
superseded_by: [D-190]
amends: []
amended_by: []
---
# D-135 - Payroll overrides: an admin correction re-seals the recap and stays until the next one (TAQ-33 PR 3)
- **Status.** accepted 2026-12-16.
- **Context.** D-134 seals each payroll close, but an admin must still be able to correct a closed month (a bonus agreed later, a paper timesheet). The correction needs its own audit trail and must not break the seal or the chain.
- **Decision.** `payroll_overrides` records admin corrections; same-tx update of `recap_runs.totals_hash` + `chain_append(payroll_close, override)` keeps the seal and the chain intact. Table (migration 024): `payroll_overrides(id, recap_run_id FK ON DELETE RESTRICT, actor, reason, before_lines, after_lines, created_at)`. `POST /reports/payroll/override {recap_run_id, reason, after_lines}` (admin) locks the `recap_runs` row, reads the current lines, writes the override, updates the hash (same canonical SHA-256 as a close) and chains it. Gross is hashed as the admin set it, not derived from the allowance.
- **Invariant: a corrected month stays corrected until the next override.** `payroll.CloseRun` returns the latest `after_lines` of a month that has an override, for the report and the scorecard alike. Later changes to attendance or payroll rules do not recompute it, and no further run is sealed for it. The returned lines must hash to the sealed `totals_hash`; if they do not, the read fails instead of showing unsealed figures. The report says so through `overridden: true`.
- **What is refused.** 409 `payroll_period_open` while the month has not ended in the site's time zone (a correction would freeze a month still being worked). 409 `override_totals_recompute_failed` when attendance or rules changed since the admin opened the report, so `recap_run_id` is no longer the current run. 400 `override_lines_invalid` for negative or impossible figures, a line of another site, and a guard who is unknown, listed twice or missing: a correction changes figures, not who is in the recap.
- **Migration.** The `record_chain.origin` CHECK of migration 011 gains `'override'`. The down migration narrows it again as `NOT VALID`: existing override entries stay and new ones are refused. Deleting them was considered and is not possible: `record_chain` is append-only by trigger, and removing an entry breaks every later link.
- **Known limit.** Two admins who correct the same run from the same view both succeed, one after the other; the second replaces the first. Both are recorded, and the second's `before_lines` show what it replaced.
- **Web.** `/reports/payroll` (admin, supervisor, HR) shows the recap with an *Override* button for admins. CSV/XLSX export is PR 4.
- **References.** `backend/migrations/024_payroll_overrides.up.sql`, `backend/internal/payroll/override.go`, `backend/internal/handler/payroll_override.go`, `backend/internal/repository/payroll_override.go`, `web/src/pages/reports/payroll/`, D-133 (rules), D-134 (seal), D-109 (client users see no pay figures).
