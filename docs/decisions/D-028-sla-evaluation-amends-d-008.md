---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: [D-008]
amended_by: []
---
# D-028 — SLA evaluation (amends D-008)
- **Date:** 2026-10-12 · **Status:** Accepted (audit F2)
- Ended sessions (incl. abandoned/early-ended) are evaluated once
  (`sla_checked_at`): late and missed checkpoints are breaches. A running
  session breaches only when a later scan arrived or the tablet has been online
  (`devices.online_since`) across the due time (1 min grace), so offline
  patrols synced later produce no false alerts.
