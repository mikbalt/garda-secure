---
status: Accepted
date: 2026-10-08
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-020 — Supervisor read access in the web app
- **Date:** 2026-10-08 · **Status:** Accepted (confirmed by product owner)
- Supervisors see Schedules, Guards and Patrol routes (incl. QR printing)
  read-only, matching what the API allows them to read. Only admins edit.
  Role → page mapping lives in `web/src/lib/roles.ts`.
