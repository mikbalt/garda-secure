---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-033 — Data integrity and evidence
- **Date:** 2026-10-12 · **Status:** Accepted (audit BE-S1/S2/S4/S8/S9)
- Idempotent replays return a record only to the same site/session/guard,
  otherwise 409 `id_conflict`.
- Photos are write-once (identical retry 200, otherwise 409 `media_exists`),
  metadata (EXIF/GPS) stripped server-side, photos bucket versioned; photo
  access depends on kind and role.
- `audit_log` is append-only (trigger), written synchronously with a redacted
  body summary and before/after for key changes; `GET /audit`. Client IP from
  `X-Real-IP` of trusted proxies only.
- `received_at` + `flags` (`late_sync`, `clock_ahead`, `backdated_on_time`,
  `gps_far`, `too_fast`) on attendance/scans/incidents/SOS; suspicious
  clock-ins go to the review queue.
- Limits: 64 KB JSON bodies, field length limits, Redis rate limits (fail open).
