---
status: Accepted
date: 2026-12-20
supersedes: []
superseded_by: []
amends: [D-158]
amended_by: [D-160, D-161]
---
# D-159 - Web API resources: the lint as built, resource tests and key rule K4 (amends D-158)
- **Status.** accepted (2026-12-20).
- **Context.** D-158 described the first ESLint ratchet. Reviews of the TAQ-100 PRs (#223, #228, #229) found ways
  around it, and QA found a factory whose key missed an input: `users.list` read `max` but left it out of the key.
  D-158 otherwise stands. This decision replaces its description of the lint and adds two rules.
- **Lint.** It applies to `web/src` outside `src/api`, `src/demo`, `src/bootstrap`, `src/test` and tests.
  - `no-restricted-imports` bans the default `apiClient`, `apiGet` and `apiGetPage` from `api/client` and `api/paging`,
    with or without a `.ts` or `.js` suffix. It also bans value imports of `axios` and of any `axios/*` subpath; type
    imports are allowed. `src/i18n/errors.ts` uses `axios.isAxiosError` as a value, so it is exempt from the axios
    ban only and keeps the helper ban.
  - `no-restricted-syntax` bans these calls:
    - `fetch(`;
    - `window.fetch`, `globalThis.fetch` and `self.fetch`, also written computed (`window['fetch']`);
    - a dynamic `import()` of `api/client` or `api/paging`, with or without a suffix.

    A `queryKey` value passes only in a resource shape: a member (`x.key`) or a method call on a member
    (`x.site(id)`, `x.list().queryKey`). Array literals, identifiers (including shorthand `{ queryKey }`),
    spreads, calls to local functions and conditional keys all fail. A conditional key becomes one factory
    method that returns the right `queryOptions`; there is no lint exception for it.
  - Files not yet converted are listed in `UNCONVERTED` in `web/eslint.config.js`. That list turns both rules off.
- **Accepted residual risk.** Review catches two shapes the lint cannot. The first is a method call on a literal
  (`queryKey: ['k'].slice()`), which passes as a method call. The second is a key object local to a component
  (`const K = { a: ['x'] }` used as `K.a`), which passes as a member. Following bindings would need a custom rule.
- **K4.** Every argument a factory's `queryFn` reads is part of its key, so two requests that differ never share a
  cache entry. The first and only fix is `users.list`: its key is now `['users', { q, role, status, first, max }]`
  (it was `['users', { q, role, status, first }]`). This is the one key change TAQ-100 allows. Every other key keeps
  the literal it replaced (D-158).
- **Resource tests.** Each `web/src/api/resources/<group>.ts` has a table-driven `<group>.test.ts`, built on
  `web/src/test/resourceCases.ts`. The tests install an axios adapter on the real `apiClient`. For each factory
  method, they assert:
  - the exact `queryKey`, which keeps the K1 table as a test;
  - the verb, the path and the params, including `site_id`;
  - the decoded body;
  - that a request function returns `r.data`.

  A dropped `site_id` or a wrong key root fails a test.
- **Consequences.** A new resource file comes with its test, in the same PR. A key that reads a new argument adds it
  to the key. Resource files so far: `clients.ts`, `devices.ts` (devices, device accounts), `system.ts` (backups,
  system status and update), `org.ts` (sites, me, users, dashboard, dashboard sites), `people.ts` (guards, shifts,
  shift templates, daily attendance, attendance review, attendance history).
- **References.** `web/eslint.config.js`; `web/src/api/resources/clients.ts`, `devices.ts`, `system.ts`,
  `org.ts`, `people.ts` and their `*.test.ts`; `web/src/test/resourceCases.ts`.
