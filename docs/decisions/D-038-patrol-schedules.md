---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-038 — Patrol schedules
- **Date:** 2026-10-12 · **Status:** Accepted
- Schedule windows per route (weekdays, start/end, every N minutes, grace);
  expectations materialised 48 h ahead; matched by session event time, one
  session per expected patrol, late starts recorded within 12 h. Missed patrols
  raise `patrol_not_started` even when the tablet is offline. Compliance = on
  time / decided (`GET /reports/patrol-compliance`, KPI, monthly recap).
