---
status: Accepted
date: 2026-10-07
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-013 — Times and time zones
- **Date:** 2026-10-07 · **Status:** Accepted
- All timestamps UTC. Day/month boundaries computed in the site's IANA zone in Go;
  the binary embeds `time/tzdata`. Night shifts belong to the day they start.
