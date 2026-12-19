---
status: Accepted
date: 2026-12-08
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-100 - Per-client SLA and compliance scorecard (TAQ-28)
- **Date:** 2026-12-08 · **Status:** Accepted
- Measures reuse existing definitions (patrol completion, schedule compliance, attendance and
  on-time rate). The product had none for response time: it is the **median** minutes from the
  server receiving an SOS to its verified acknowledgement, shown with the number of alerts and of
  answered ones. Incidents have no response timestamp and are not measured.
- The response target is **not met** while any alert of the month is unanswered (an unverified
  acknowledgement does not answer it): the median alone would hide them.
- In WhatsApp the scorecard follows the recap, so message limits cut it before the guard lines.
- Targets are unset until an admin enters them. Migration 018 `sla_targets`: one row per client
  company, or per realm for sites without one (realm-per-client installs). They do not carry
  over when a realm's sites are later grouped into a client; enter them again.
- Only an admin without a `sites` limit sets targets, since they cover sites a limited one
  cannot see.
- The web scorecard adds up the sites of one client within the caller's `Scope`. The monthly
  e-mail holds **only the site it is sent for**: recipient rules are per site, and one
  recipient of a site must not receive another site's figures.
- Aggregates only, no guard names or employee IDs (design choice B is open).
- The Indonesian monthly recap now says "Satpam" instead of "Petugas".
