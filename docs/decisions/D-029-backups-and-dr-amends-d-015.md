---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: [D-015]
amended_by: []
---
# D-029 — Backups and DR (amends D-015)
- **Date:** 2026-10-12 · **Status:** Accepted (audit BE-R3, INF-B*)
- RPO 24 h / RTO 4 h. Daily `pg_dump` of the app DB **and** Keycloak DB at
  `BACKUP_HOUR` in `BACKUP_TZ` (Asia/Jakarta), `BACKUP_TIMEOUT` per dump,
  password via `PGPASSWORD`, serialised by an advisory lock; failures/staleness
  raise ops alerts. Nightly encrypted restic copy (backups + photos + config
  bundle) to `OFFSITE_BACKUP_REPO` on another disk/NAS, 30 daily + 12 monthly,
  monthly `restic check`. Pre-deploy dumps. Quarterly restore drill (runbook §5).
