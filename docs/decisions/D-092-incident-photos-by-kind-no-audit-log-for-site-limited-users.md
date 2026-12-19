---
status: Accepted
date: 2026-12-08
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-092 - Incident photos by kind; no audit log for site-limited users (TAQ-25, design PR 0)
- Status: accepted 2026-12-08. No migration.
- `POST /incidents` accepts only `incident` photo keys of the tablet's site (400 `invalid_object_key`). `GET /incidents/:id` and its PDF
  also leave out other keys, because rows stored before are hash chained and stay as they are. List and report rows still carry and count
  the stored keys; `GET /media/url` checks the role by kind, so a key alone opens nothing.
- `GET /audit` answers 403 `audit_site_limited` to a user with a `sites` claim: audit rows have no site.
