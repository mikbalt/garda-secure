---
status: Accepted
date: 2026-11-26
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-070 — Fraud-signal dashboard: review marks live in their own table

- **Date:** 2026-11-26 · **Status:** Accepted (TAQ-21; defaults taken by the agent, owner may overrule)
- `GET /flags` lists the existing plausibility flags (D-035) across attendance, scans, sessions, incidents, SOS,
  defects and visitors, one row per flag; `POST /flags/review` marks one reviewed. Roles: `admin`, `supervisor`
  (same as the attendance review queue). Read-only for `hr` and `client-readonly`: they get 403.
- The mark is a row in `flag_reviews` keyed by (kind, record id, flag). The flagged record is never written, so
  records covered by a hash chain stay intact. The first review wins; there is no un-review.
- `qr_unsigned` (legacy plain QR) is hidden unless asked for, as in the patrol report's flagged-scan count.
- A repeat review (also two at once) keeps the first reviewer, time and note and answers `already_reviewed: true`;
  the UI says so. `flag_reviews` rows cannot be updated (trigger in migration 012). A REVOKE was not used: the app
  role owns its tables (infra/postgres/init/01-roles.sh has no separate migration role), so it would not bind.
- `GET /flags` needs `from` and `to` (max 92 days) and offset <= 5000; ids, sites and days are filtered inside each
  record table before the union.
- The record link carries `?site=` (the page switches the top-bar site) and, for attendance, scans, sessions and
  incidents, `?date=`.
- The page has its own site/guard filters (all sites by default) instead of the global site selector, like the
  audit log; it is realm-wide. "Open record" opens the right page, tab and (attendance) day; the pages do not
  focus a single record yet.
