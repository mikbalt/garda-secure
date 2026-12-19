---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: [D-010]
amended_by: []
---
# D-026 — Notification outbox and dispatch (amends D-010)
- **Date:** 2026-10-12 · **Status:** Accepted (audit BE-R1/R2/R5)
- Deliveries (`notification_log`) are written in the same transaction as the
  SOS/incident/defect/clock-in that caused them; a replay re-stages missing
  deliveries (24 h, same site). Workers claim due rows from Postgres
  (`FOR UPDATE SKIP LOCKED` + lease); Redis `notifications:wake` only wakes them.
- `NOTIFY_WORKERS` senders (default 4); one serves only SOS. Every send has a
  timeout (SMTP dial + deadline). SOS retries 10/20/30 s then every 60 s for
  30 min; other events 30 s, 2, 10, 30 min. A manual retry = one attempt.
