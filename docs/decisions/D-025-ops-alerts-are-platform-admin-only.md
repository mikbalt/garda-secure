---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-025 — Ops alerts are platform-admin only
- **Date:** 2026-10-12 · **Status:** Accepted
- The install-wide operations alerts (`/notifications/ops-event-types`,
  `/notifications/ops-rules`, `/notifications/ops-log`, from the reliability
  work) need the `platform-admin` role, like the channel settings and backups
  (security work, BE-S3). They cover every tenant, so a realm `admin` must not
  read or receive them. Per-realm notification rules and logs stay `admin`.
