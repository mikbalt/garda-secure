---
status: Accepted
date: 2026-12-20
supersedes: []
superseded_by: []
amends: [D-159]
amended_by: [D-161]
---
# D-160 - The attendance history key records the id kind (amends D-159)
- **Status.** accepted (2026-12-20).
- **Context.** D-159 named `users.list` as the only key change TAQ-100 allows. In TAQ-100 PR 5 the Architect found
  a second K4 break. `attendanceHistory.of` keyed on `attendance_id ?? shift_id` but chose the URL by testing
  `attendance_id` for truthiness. A row with an empty `attendance_id` therefore fetched the shift URL under the key
  `['attendance-history', '']`, and every such row shared that one entry.
- **Decision.** One predicate picks both the key and the URL, and the key records which id it holds:
  `['attendance-history', 'attendance' | 'shift', id]`. Prefix invalidation on `['attendance-history']` keeps
  working. TAQ-100 now allows two key changes, `users.list` (D-159) and this one. Every other key keeps the literal
  it replaced (D-158).
- **Consequences.** `web/src/api/resources/people.test.ts` covers both kinds and the empty `attendance_id` case.
  This PR also adds the resource files `patrol.ts` (patrol routes, route schedules, live patrol, sessions, floor
  plans) and `media.ts` (media URLs, record chain), each with its test as D-159 requires.
- **References.** `web/src/api/resources/people.ts`, `people.test.ts`; `web/src/api/resources/patrol.ts`,
  `media.ts`; D-158, D-159.
