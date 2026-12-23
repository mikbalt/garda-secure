---
status: Accepted
date: 2026-10-07
supersedes: []
superseded_by: []
amends: []
amended_by: [D-195]
---
# D-001 — Shared tablets: device token + local PIN (PRD OQ-9)
- **Date:** 2026-10-07 · **Status:** Accepted
- Each tablet is a Keycloak user with realm role `device`, logging in through the
  public client `securepatrol-tablet` (password grant + offline token).
- The tablet calls `POST /device/register`; it stays `pending` until an admin
  approves it and assigns exactly one site. Admin can revoke at any time.
- Guards unlock the tablet with a 4–6 digit PIN verified **locally** against a
  bcrypt hash from `GET /device/roster`, so switching guards works offline.
- Every tablet request sends the device token plus `X-Guard-ID`; the API checks
  the guard is active and assigned to the device's site.
- Trade-off: PIN hashes on the device are brute-forceable offline (short PINs).
  Mitigation: bcrypt cost, encrypted on-device storage, device revocation.
