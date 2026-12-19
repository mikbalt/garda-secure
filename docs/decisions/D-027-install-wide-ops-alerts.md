---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-027 — Install-wide ops alerts
- **Date:** 2026-10-12 · **Status:** Accepted
- `ops_alert_rules` (no site) for `ops_backup_failed`, `ops_backup_stale`
  (> 26 h), `ops_sos_undelivered` (SOS delivery gave up or site has no SOS
  rule) and `ops_job_failing`. Platform-admin only (D-025). Platform alerts
  (worker down, disk, certs, SOS unacknowledged) come from Alertmanager.
