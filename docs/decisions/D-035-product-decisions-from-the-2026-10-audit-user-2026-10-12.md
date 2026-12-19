---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: []
amended_by: [D-059]
---
# D-035 — Product decisions from the 2026-10 audit (user, 2026-10-12)
- **Date:** 2026-10-12 · **Status:** Accepted
- **Guard identity — both:** when online, unlocking verifies the PIN on the
  server and yields a short-lived signed guard token sent with every request;
  offline work stays possible but is flagged `guard_unverified` for review.
  Checkpoint QR codes are signed (HMAC) and verified by the server.
- **Patrol schedules:** routes get schedules; a "patrol not started" alert
  fires when a scheduled patrol is late; reports show schedule compliance.
- **Client scoping per site:** a user's allowed sites (Keycloak user attribute,
  managed from the web user-management page); empty = whole realm.
- **Incident notifications:** new event `incident_filed` (every incident) next
  to `incident_high`; admins choose per site via rules.
- **Amendments:** stay direct (supervisor/admin, reason required); reports and
  exports show the effective (amended) values.
- **Live map:** site floor plan (uploaded image) with checkpoints placed on it —
  fully on-prem; no online map tiles.
- **Clock window:** keep current behaviour (clock-in from start − window until
  shift end, late after start; clock-out until end + window). The PRD follows.
