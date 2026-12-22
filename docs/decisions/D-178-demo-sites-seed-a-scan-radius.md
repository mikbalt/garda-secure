---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-178 - Demo sites seed a scan radius
- **Status.** accepted (2026-12-22, TAQ-139). No API change.
- **Context.** The two seeded demo sites had no `config_json.scan_radius_m`, so the demo world did not show the
  field D-173 added to the site form as a stored value.
- **Decision.** Both seeded sites store the API default, `scan_radius_m: 150`.
- **Test.** `web/src/demo/world.test.ts` asserts every seeded demo site has a positive scan radius.
