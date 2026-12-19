---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-042 — Site scoping by token claim `sites` (F4, implements D-035)
- **Date:** 2026-10-12 · **Status:** Accepted
- User attribute `sites` → access-token claim via a mapper on the web client.
  Non-empty claim limits `siteFor` and every realm-wide list; other sites answer
  404. Empty/missing = whole realm; a claim with only invalid values = no site.
  `/audit` stays realm-wide (admins only).
