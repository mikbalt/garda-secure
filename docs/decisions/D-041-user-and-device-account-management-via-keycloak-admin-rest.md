---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: []
amended_by: [D-052, D-195]
---
# D-041 — User and device-account management via Keycloak Admin REST (F1, NFR-09)
- **Date:** 2026-10-12 · **Status:** Accepted
- Per realm a confidential client `securepatrol-admin-api` (service account with
  only `view-users`, `query-users`, `manage-users`, `view-realm`), created by
  `keycloak-config.sh`; secrets in `infra/secrets/keycloak-admin-clients`
  (compose secret, re-read by the API).
- `/users` and `/device-accounts` (admin, own realm): assignable roles admin,
  supervisor, hr, client-readonly; `platform-admin` only by a platform-admin;
  no self-lockout; site-scoped admins confined to their sites. Temporary
  passwords shown once, never audited. Tablet accounts `device-<slug>` with only
  the `device` role and an `@device.invalid` e-mail (Keycloak 24 profile).
