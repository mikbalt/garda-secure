---
status: Accepted
date: 2026-10-14
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-053 — Product name GARDA (rebrand from SecurePatrol)
- **Date:** 2026-10-14 · **Status:** Accepted (user decision)
- The product is called **GARDA** (all caps, no tagline) everywhere users see
  it: web, tablet app, e-mail/WhatsApp texts, exports, Keycloak display names
  (`GARDA — <client>`), alerts, dashboards and docs. Tablet app id
  `id.co.garda.tablet` (Android + iOS); nothing was deployed, so no migration.
- Technical identifiers keep `securepatrol` (Go module/binary, Dart package,
  Keycloak client and realm IDs, database/MinIO/Redis names, `sp_` metrics, `SP1:`
  QR prefix, HKDF info strings, method channel, Docker images/network):
  renaming them would break tokens, keys and data for no user benefit.
- One icon source `branding/icon.svg`; `branding/generate.sh` produces every
  web/PWA/launcher icon and the web and tablet brand marks render that icon. The
  web app ships `/manifest.webmanifest` (needed for iOS web push).
