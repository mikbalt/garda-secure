---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: []
amended_by: [D-144]
---
# D-049 — Tablet health beacon, incident GPS
- **Date:** 2026-10-12 · **Status:** Accepted
- `POST /device/telemetry` (≤ 1/min) stores the latest beacon in
  `devices.health`, shown in `GET /devices`; gauge `sp_device_outbox_pending`.
  Incidents accept optional `gps_lat`/`gps_lng`, kept as evidence.
