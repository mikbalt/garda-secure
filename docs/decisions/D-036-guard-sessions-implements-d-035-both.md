---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-036 — Guard sessions (implements D-035 "both")
- **Date:** 2026-10-12 · **Status:** Accepted
- `POST /device/guard-sessions` checks the PIN on the server and returns a
  12 h HS256 guard token bound to guard, device and site (`X-Guard-Token`).
  5 wrong PINs lock the guard for 15 min, counted server-side across tablets;
  every attempt is audited. Verification is by event time with a 7-day grace
  for queued records; a bad token is 403 `guard_token_invalid` (never for SOS).
  Records without proof are flagged `guard_unverified`; such clock-ins go to
  review. Offline unlock with the local bcrypt PIN stays possible.
