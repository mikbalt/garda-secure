---
status: Accepted
date: 2026-10-09
supersedes: [D-017]
superseded_by: []
amends: []
amended_by: []
---
# D-024 — Mobile tablet app un-deferred (supersedes D-017)
- **Date:** 2026-10-09 · **Status:** Accepted
- Flutter 3.24 app for the shared post tablet, built against docs/api.md:
  first-run server setup (URL + organisation realm), device login with the
  Keycloak device account (password grant, offline token kept in secure
  storage), registration → wait for approval, roster sync, guard picker +
  local bcrypt PIN unlock, auto-lock after the site's idle time.
- Every field action goes through a persistent SQLite **outbox** with client
  UUIDs and event timestamps (idempotent replays, D-006); photos are saved
  locally and uploaded first with deterministic keys
  `sites/<site>/<kind>/<uuid>.jpg`. SOS jumps the queue and retries every 10 s.
- State management: `provider`; config via first-run screen with
  `--dart-define` defaults (no bundled .env asset).
- Two tablet endpoints added to the API: `GET /device/status` (acting guard's
  current shift, open attendance and running patrol) and `GET /device/sos`
  (unacknowledged SOS of the site, so supervisors on any tablet see them).
