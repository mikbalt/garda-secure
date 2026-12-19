---
status: Accepted
date: 2026-12-19
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-158 - Web API calls and query keys live in `src/api/resources` (TAQ-100)
- **Status.** accepted (2026-12-19).
- **Context.** Components retyped the same URL, response type and query key (`['clients']` in 5 files,
  `['devices']` in 6), and invalidations retyped keys by hand. One key could carry two types: Onboarding read
  `['clients']` as a local `Client`, the other screens as `ClientOrg`.
- **Decision.** One plain object per URL group in `web/src/api/resources/<group>.ts` (no barrel): `key`, optional
  `site(id)`, read factories built with TanStack's `queryOptions` (key typed to its response), and plain async
  request functions that return `r.data`. Each key equals the literal it replaces; one key, one response type.
  Screen options (`enabled`, polling, `retry`, `select`) and all invalidation stay in components. Errors, auth and
  retry are unchanged. ESLint enforces it outside `src/api`, `src/demo`, `src/bootstrap`, `src/test` and tests:
  `no-restricted-imports` bans default `apiClient` / `apiGet` / `apiGetPage` from `api/client` and `api/paging`
  (also with a `.ts` or `.js` suffix) and value imports of `axios` (type imports allowed; `src/i18n/errors.ts`
  is exempt from the axios ban only, it keeps the helper ban). `no-restricted-syntax` bans `fetch(` and
  `window.fetch` / `globalThis.fetch` / `self.fetch`, and allows a `queryKey` value only in a resource shape:
  a member (`x.key`) or a method call (`x.site(id)`, `x.list().queryKey`). Array literals, identifiers,
  spreads, local calls and conditional keys (`cond ? [...] : [...]`) fail; a conditional key becomes one
  factory method that returns the right `queryOptions`, never a lint exception. Files not yet converted are
  listed in `UNCONVERTED`.
- **Consequences.** Each conversion PR removes its files from `UNCONVERTED`; the last one deletes the list. First
  step: `clients` (ClientsTab, ClientBrandModal, useClients; the clients parts of SiteModal and Onboarding).
- **References.** `web/src/api/resources/clients.ts`, `web/eslint.config.js`.
