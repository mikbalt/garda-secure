---
status: Accepted
date: 2026-12-16
supersedes: []
superseded_by: []
amends: [D-074, D-134]
amended_by: []
---
# D-141 - Client users are read-only on the server, and may download the proof pack (TAQ-26, TAQ-27)
- **Status.** accepted (PR #182, merged). PR 1 ships the blanked values, the two tests and the sealing change; the proof pack opens with PR 2.
- **Context.** `client-readonly` (D-108) is correctly limited to its sites, but it still receives fraud flags, override
  reasons, staff names and site configuration, and opening the scorecard writes payroll seals.
- **Decision.** No new role or scope. `handler/client_view.go` blanks vendor-internal values for callers without a staff
  role. A test over the route matrix fails on any forbidden value and on any write that is not allow-listed.
  `GET /sites/:id/proof-pack` opens to `client-readonly`; the chain bundle does not. `scorecard.Collect` stops sealing;
  the monthly job and the payroll report still do.
- **Alternatives.** A `client_user` role with a `ClientSites` scope: rejected, it duplicates D-108. Hiding fields in the
  web only: rejected, the API still sends them. Separate `/client` endpoints: rejected, two sets of rules to keep equal.
- **Consequences.** Clients lose fields they see today; say so in the release notes. Amends D-074 (who) and D-134 (when a
  month is sealed). D-066 stands.
- **References.** `handler/scope.go:73`, `handler/reports.go:123`, `scorecard/scorecard.go:193`. Links D-074, D-075, D-094, D-109.
