---
status: Accepted
date: 2026-12-08
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-103 - A guard on several sites (TAQ-30)

Design: [docs/design-taq-30-rostering.md](../design-taq-30-rostering.md). Follows TAQ-25 choice
G(1), answered by the owner on 2026-12-08.

- `guards.site_id` is the home site and manages the guard; `guard_sites` (migration 020) holds extra
  sites. Tablets of all of them accept the guard with the one PIN. Wire format unchanged, so old
  tablet apps work.
- Staff who see any of a guard's sites see the guard, narrowed to those; fields, PIN and placements
  need the home site (`403 guard_managed_elsewhere`).
- Placements stay inside the caller's `Scope`: a realm's own staff place within their realm, vendor
  staff (D-104) across realms. Employee IDs stay unique only in the realm of the home site, so a
  placement across realms can meet the same number there.
- Reports stay per site. No vendor-wide recap (TAQ-33). Two sites on one day are one guard-day at
  each.
- Removing a placement does what moving does (D-102). Both are refused with `409 guard_on_duty` while
  the guard is on a shift at the site being left.
- A removal never refuses a clock-in (with its selfie), a clock-out or an SOS from that site's
  tablet: `guard_sites.ended_at` remembers the site. Other queued records stay refused until the guard
  is placed again, within the 7-day limit.
- `POST` and `PUT /guards` take `site_ids`, so a move that keeps the old site is one request and loses
  no shift.
