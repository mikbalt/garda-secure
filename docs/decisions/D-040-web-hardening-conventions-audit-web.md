---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-040 — Web hardening conventions (audit WEB-*)
- **Date:** 2026-10-12 · **Status:** Accepted
- Settings split: Channels, Backups, Ops alerts and Ops log are visible to
  `platform-admin` only; realm admins see an explanation.
- App idle logout after `IDLE_LOGOUT_MINUTES` (default 30, 0 = off) of no
  keyboard/pointer input; polling never counts as activity.
- SOS banner covers every site the user may see (`GET /sos/active`, falling
  back to per-site polling), with sound, title flash and optional desktop
  notifications.
- Demo mode refuses to start when the runtime config points at a real API or
  Keycloak unless `DEMO_FORCE=true`.
- Tests: Vitest unit tests + Playwright smoke with axe (serious/critical fail)
  in demo mode for every role at 1280 px and 390 px; the e2e server sends the
  production CSP, so CSP violations fail CI.
