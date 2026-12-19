---
status: Accepted
date: 2026-10-07
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-018 — Guards always belong to a site
- **Date:** 2026-10-07 · **Status:** Accepted
- `site_id` is mandatory when creating/updating a guard. The guards table has no
  realm column; the site is what scopes a guard to a client realm, so unassigned
  guards would leak across realms.
