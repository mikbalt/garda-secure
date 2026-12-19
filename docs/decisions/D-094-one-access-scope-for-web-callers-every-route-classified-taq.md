---
status: Accepted
date: 2026-12-08
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-094 - One access scope for web callers; every route classified (TAQ-25, design PR 1)
- Status: accepted 2026-12-08. No migration, no behaviour or API change.
- `model.Scope` (`Principal.Scope()`) is what a web caller may see: its realm, narrowed by the `sites` claim. `siteFor`, the tablet
  checks, user and tablet-account visibility, `/audit` and the site, guard and tablet lists use it. A handler must not decide access by
  comparing realms or reading the claim itself. `p.Realm` stays where it is identity, a write, Keycloak administration or the caller's own
  push data; the push audience snapshot changes with enforcement (design PR 3).
- `ListDevicesByRealm` stays, without a site scope, to match tablet accounts: with one, an account linked to another site's tablet would
  look unassigned and become visible.
- `TestRouteMatrix` fails on a route of `handler.Mount` that is not listed as scoped, list, own-data, platform or public. Today's tenants
  are two realms and a sites claim; the later TAQ-25 steps add client companies to it.
- Addendum to D-092: for rows stored before it, the `incident` object of `GET /incidents/:id` also still carries the stored keys, like
  list and report rows. No photo is served for them.
