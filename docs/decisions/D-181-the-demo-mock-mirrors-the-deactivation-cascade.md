---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-181 - The demo mock mirrors the deactivation cascade
- **Status.** accepted (2026-12-22).
- **Context.** Deactivating a guard ends their templates and removes their future shifts in the backend (D-170), but
  the web demo mock left both in place, so the demo showed rosters the real app no longer has (TAQ-142).
- **Decision.** The mock's `PUT /guards/:id`, when it turns an active guard inactive, deactivates all their templates
  and drops their shifts without attendance that start more than 24 hours later, at every site, as
  `repository.CloseRosterOnDeactivation` does. The mock keeps no `deactivated_at`, so the bound counts from the request.
- **Consequences.** Demo rosters and shift lists match the API after a deactivation; activating the guard again
  restores nothing, as in the API.
