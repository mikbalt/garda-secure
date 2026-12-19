---
status: Accepted
date: 2026-12-08
supersedes: []
superseded_by: []
amends: []
amended_by: [D-109, D-113]
---
# D-108 - Client logins (TAQ-25, design PR 5)
- **Date:** 2026-12-08 · **Status:** Accepted. No migration.
- `/users` takes `client_org`. In `VENDOR_REALM` a `client-readonly`-only account must have one, no other account may, its
  `sites` are that client's or `by-client` (stored when none are chosen), and only an unrestricted vendor admin changes it.
  Disabling an account is never refused. A bound account without `sites` is not widened silently.
- Employee ID numbers (choice B) are left out for every caller without `admin`, `supervisor` or `hr`: `/attendance/daily`,
  both attendance reports in JSON, CSV and XLSX, and the recap e-mail and WhatsApp text of a site that has a client.
- OTP (choice I): `client-readonly` joins `mfa-required`, so every existing client user in every realm enrols at the deploy.
- Rollback step 0 is `infra/scripts/client-rollback-check.sh` (read-only, exit 1 while an account must be disabled).
- Operator-facing changes of a release are written in `docs/release-notes.md`.
- Guard data going to a client still needs the owner's UU PDP check; the software does not decide it.
- Not built: web screens for clients and client users (design PR 6), enable guide and rehearsal (PR 7).
