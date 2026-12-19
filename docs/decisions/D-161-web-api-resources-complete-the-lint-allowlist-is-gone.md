---
status: Accepted
date: 2026-12-20
supersedes: []
superseded_by: []
amends: [D-159, D-160]
amended_by: []
---
# D-161 - Web API resources complete: the lint allowlist is gone, K4 clarified (amends D-159, D-160)
- **Status.** accepted (2026-12-20).
- **Context.** TAQ-100 PR 8 (the last one) converts the report and payroll screens. After it, no file in `web/src`
  outside the permanent excludes calls the API inline. Reviews of PRs 4 to 7 also refined three points of D-159 and
  D-160. D-159 and D-160 otherwise stand.
- **The allowlist is gone.** `UNCONVERTED` and its override block are deleted from `web/eslint.config.js`. Every
  API call in `web/src` outside the permanent excludes (`src/api`, `src/demo`, `src/bootstrap`, `src/test` and tests)
  goes through `src/api/resources`. `npm run lint` passes with no allowlist. The `src/i18n/errors.ts` axios exemption
  of D-159 stays. One-off file downloads (`fetchFile`, `downloadFile`, `saveFile`) stay allowed everywhere. Report
  paths that serve both the screen and the download are named once, in `reportPaths` in `resources/reports.ts`.
- **The fetch rule bans member access, not only calls.** The selector on `window`, `globalThis` and `self` matches
  any member access to `fetch`, plain or computed. So `const f = window.fetch` fails, as well as `window.fetch(...)`.
  D-159 described this as a ban on calls. The stricter rule is the intended one.
- **K4, clarified.** D-159 said every argument a factory's `queryFn` reads is part of its key. The rule is this: an
  input must be in the key only if it can change while the key stays the same.
  - A value derived from a key element is covered by that element. A site's time zone comes from its `siteId`, so a
    key with `siteId` need not also hold the zone.
  - Today's date may stay out of the key only on a polling query, which picks up the new day on its next poll. A
    query that reads today's date and does not poll puts the date in its key, as `attendanceDaily.day` does.
  - The polling cases are `patrolSessions.recent` (onboarding, polled) and `incidents.recent` (dashboard, polled
    every 60 s).
- **The collision D-160 closed.** D-160 described rows with an empty `attendance_id`. The old key,
  `['attendance-history', attendance_id ?? shift_id]`, also mixed the two id kinds. A row with `attendance_id` X and
  another row with `shift_id` X shared one cache entry, and the second row was served the first one's history,
  fetched from the wrong URL. The key `['attendance-history', kind, id]` keeps the two kinds apart.
- **Residual risks, accepted and left to review.** The lint guards against drift, not deliberate evasion. It does
  not catch:
  - a method call on a literal key (`queryKey: ['k'].slice()`), which passes as a method call;
  - a key object local to a component (`const K = { a: ['x'] }` used as `K.a`), which passes as a member;
  - a template-literal fetch or import: `` window[`fetch`] ``, `` import(`../api/client`) ``.

  Each would need a custom rule that follows bindings or template values. That is not worth it.
- **Consequences.** A new API call goes into a resource file with its table-driven test (D-159). The lint fails
  any inline call, key literal or helper import outside `src/api`; there is no list to add a file to. Resource
  files: `clients.ts`, `devices.ts`, `system.ts`, `org.ts`, `people.ts`, `patrol.ts`, `media.ts`, `incidents.ts`,
  `notifications.ts`, `push.ts`, `reports.ts` (report queries and download paths, scorecard, payroll recap,
  override and export file, export audit, share file and share audit), `payroll.ts` (payroll rules, payroll export
  templates).
- **References.** `web/eslint.config.js`; `web/src/test/resourceCases.ts`; `web/src/api/resources/clients.ts`,
  `devices.ts`, `system.ts`, `org.ts`, `people.ts`, `patrol.ts`, `media.ts`, `incidents.ts`, `notifications.ts`,
  `push.ts`, `reports.ts`, `payroll.ts` and their `*.test.ts`; D-158, D-159, D-160.
