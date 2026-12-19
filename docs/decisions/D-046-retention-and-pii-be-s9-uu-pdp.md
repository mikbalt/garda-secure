---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-046 — Retention and PII (BE-S9, UU PDP)
- **Date:** 2026-10-12 · **Status:** Accepted
- Hourly retention job: visitor logs + photos 365 d, selfies 365 d, attendance/
  scan GPS 365 d, notification bodies/recipients 180 d, evidence photos kept
  (`RETENTION_*_DAYS`, 0 = forever); all object versions deleted. `audit_log` is
  never purged in v1. Visitor ID numbers AES-GCM encrypted (HKDF from
  `SETTINGS_ENCRYPTION_KEY`, info "securepatrol pii v1"), masked except on the
  visitor detail for admin/supervisor.
