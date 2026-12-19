---
status: Accepted
date: 2026-10-13
supersedes: []
superseded_by: []
amends: [D-010, D-047]
amended_by: []
---
# D-050 — Notification channels: e-mail and WhatsApp only
- **Date:** 2026-10-13 · **Status:** Accepted (user decision; supersedes the
  "LINE/Telegram in v2" parts of D-010 and D-047)
- LINE and Telegram are dropped from the roadmap. The channel registry stays as
  the internal validation mechanism (no DB CHECK), with exactly `email` and
  `whatsapp`; unknown channels are rejected (`invalid_channel`).
