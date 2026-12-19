---
status: Accepted
date: 2026-12-08
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-102 - A guard never has two shifts at once (TAQ-30)

Design: [docs/design-taq-30-rostering.md](../design-taq-30-rostering.md).

- `[start, end)` of one guard never overlaps, over all sites, compared as instants. Travel time
  between sites is not modelled.
- Enforced by a trigger on `shifts` (migration 019) under a per-guard transaction lock, not by an
  exclusion constraint, which could not be added to data that already overlaps. Old overlaps stay
  until edited.
- API: `409 shift_overlap`, which never says where the other shift is (an admin can still infer
  when a guard is busy). A one-off on a day a template will generate beyond the horizon is refused
  too. Two active templates of a guard may not collide. A template day that falls on a one-off shift is skipped and counted
  (`skipped_shifts`): the one-off is the deliberate exception.
- Moving a guard deactivates their templates and removes their future shifts without attendance at
  the site they leave; migration 019 does that once for earlier moves and keeps what it removed in
  `roster_cleanup`.
- A template day without a shift is shown on the template (`skipped_days`) and logged.
