---
status: Accepted
date: 2026-12-08
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-104 - Vendor staff see every client (TAQ-25, design PR 4)
- **Date:** 2026-12-08 · **Status:** Accepted. No migration.
- Owner choices of `docs/design-taq-25-multi-client.md` section 8: C(2) `admin`, `supervisor` and `hr` of the vendor realm see every
  client, narrowed per person by `sites`; B(2) hide employee IDs from client users; I(2) OTP for client users; H(2) new clients live
  inside the vendor realm (changes PRD OQ-6 / FR-AUTH-06; existing realms stay); A, D, E, F, G as recommended. B and I are built in
  design PR 5.
- `Scope` has `AllRealms`, set only for staff of a usable `VENDOR_REALM` without a `client_org` claim. It takes effect with the
  deploy on any install that already has `VENDOR_REALM` set.
- A tablet is assigned only to a site of its own realm (409 `device_realm_mismatch`). Another realm's tablets without a site are for
  vendor admins not limited by `sites`.
- Push: from another realm only vendor staff are admitted to a site's audience, never a snapshot that names a client (closes the note
  in D-098). Events without a site reach unlimited vendor staff.
- A vendor admin naming a client with its own realm creates the site there. Employee IDs are unique in the realm of the guard's site.
  Staff who see both sites may move a guard between clients (choice G).
- The export log belongs to the site (site's realm, listed by site) and its actor is `realm/username`. An unlimited vendor admin
  reads the audit log of every realm; vendor changes to another realm's site are logged under the vendor realm.
- Found while building: the scorecard grouped sites without a client by "no client" alone; with several realms in scope it now also
  groups them by realm.
