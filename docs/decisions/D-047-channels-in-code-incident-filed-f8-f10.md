---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: []
amended_by: [D-050]
---
# D-047 — Channels in code, `incident_filed` (F8, F10)
- **Date:** 2026-10-12 · **Status:** Accepted
- Channel registry `notification.Channels` replaces the DB CHECK
  (`GET /notifications/channels`). `incident_filed` fires for every incident,
  next to `incident_high` (D-035).
