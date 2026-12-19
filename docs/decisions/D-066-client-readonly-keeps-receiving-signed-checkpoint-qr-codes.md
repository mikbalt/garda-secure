---
status: Accepted
date: 2026-11-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-066 — client-readonly keeps receiving signed checkpoint QR codes

- `GET /patrol/routes` returns valid signed QR payloads to `client-readonly` (audit 2026-11-21).
- Decided by the product owner (2026-11-22): keep it. The codes are printed and stuck at the
  checkpoints, so they are not secret from anyone on site; the client prints sheets too.
- The protection of a scan is the tablet, the guard and the scan radius, not the secrecy of the code.
