---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-032 — platform-admin and token binding
- **Date:** 2026-10-12 · **Status:** Accepted (audit BE-S3/S6; user decision)
- Install-wide settings (channels, backups, ops alerts) need realm role
  `platform-admin` (optionally limited by `PLATFORM_ADMIN_REALMS`) — held only
  by the operator. Realm `admin` administers its own realm only.
- Only access tokens (`typ: Bearer`) are accepted; web roles count only from
  the web client, `device` only from the tablet client.
- Changing a channel's destination requires re-entering its secret; WhatsApp
  URLs allow-listed; SMTP hosts must be public or allow-listed (checked again at
  connect time).
