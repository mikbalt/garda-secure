---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-170 - Deactivating a guard closes their roster past the SOS bound
- **Status.** accepted (2026-12-22).
- **Context.** Moving a guard closes their roster at the site they leave (D-102), but deactivating one left their
  templates active and their future shifts in place at every site, so rosters, shift lists and absence counts kept a
  guard who no longer works (TAQ-123).
- **Decision.** When `PUT /guards/:id` turns an active guard inactive, the same transaction deactivates all their
  templates and deletes their shifts without attendance that start more than 24 hours after `deactivated_at`, at every
  site. Shifts inside that bound stay, as when a template of an inactive guard is edited, so the SOS of a running or
  same-day shift still counts (D-110).
- **Consequences.** The cascade crosses realms: the guard's status is one for all sites (D-110), so the home admin's
  deactivation also clears shifts at a vendor site that admin cannot see. Activating the guard again restores neither
  templates nor shifts; an admin activates the templates again. Handing such a template to another guard
  needs `"active": true` in the same edit.
