---
status: Accepted
date: 2026-12-16
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-142 - Overview of all visible sites: one live query, no cache, vendor staff only (TAQ-31)
- **Status.** accepted (PR #189, merged).
- **Context.** Vendor staff need open incidents, missed patrols and absent guards of every site in under 2 s for 10 sites.
  Today shows one site at a time.
- **Decision.** `GET /dashboard/sites` runs one aggregate query over the sites in the caller's `Scope`, for `admin` and
  `supervisor`. It takes no site parameter. "Today" is each site's own day. The page `/overview` lists the worst site
  first, grouped by client, and a count opens the existing page for that site. The menu shows it from two sites up.
- **Not for clients.** The design draft also opened it to `client-readonly`. The task for this PR keeps it to vendor staff,
  so the answer may carry staff figures (guard head count, last sealed payroll month) without a client projection.
- **Figures.** Open incidents, absent guards, shifts and running patrols are counted as on Today. SLA breaches are those of
  patrols started today. A payroll month counts as sealed only if that happened after it ended, because opening the payroll
  report also seals a running month.
- **Cost.** Existing indexes are enough. Measured on embedded Postgres 16 with 100 sites and a year of data (146,000 shifts
  and incidents, 438,000 sessions and scheduled patrols), warm cache, on a busy PC: 13 ms at p50 and 21 ms at p95 for 10
  sites, 119 ms and 157 ms for 100.
- **Alternatives.** Scorecard roll-up: rejected, monthly figures without open incidents. Materialized view: rejected, stale
  and not refreshable by the runtime role. Calling `/dashboard/summary` per site: rejected, the design measured it three to
  four times slower.
- **Consequences.** Above 500 ms at p95, add the partial index on open incidents (it brought 100 sites from 119 ms to 38 ms
  in the same test); a cache only after that. A cold cache was not measured.
- **References.** `repository/overview.go`, `handler/overview.go`, `web/src/pages/overview/index.tsx`. Links D-038, D-094,
  D-100, D-104, D-134, D-141.
