---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-186 - The client companies list is not re-asked on mount after an error
- **Status.** accepted (2026-12-22, TAQ-145). No API change.
- **Context.** Without `VENDOR_REALM`, `GET /clients` answers 409 `clients_disabled` by design: the wizard hides
  its client step. The wizard waits for that answer before it shows any step, and its site form (`SiteModal`)
  reads the same query. A failed query has no data, so TanStack Query loads it again whenever a new component
  mounts, and that reload sets it back to "pending". So *Buat lokasi* opened the form, the form re-asked
  `/clients`, the page went back to its skeleton and closed the form, and when the 409 came back the form opened
  again. Each pass was one request, so the loop ran as fast as the API answered: about 4 req/s in the demo
  (fake latency), 110 to 1,118 req/s on a real install. The page stayed a skeleton.
- **Decision.** `clients.list()` sets `retryOnMount: false`. `clients_disabled` and `vendor_admin_required`
  only change with server config, so a form or page that mounts uses the cached answer. A real fetch still
  happens on first use, after cache garbage collection, on an explicit retry (the *Coba lagi* buttons) and on
  invalidation. This applies to every consumer of the query: wizard, site form, client tab and user forms.
- **Test.** `web/src/pages/Onboarding.test.tsx` "opens the location form once when client companies are not
  enabled": the form stays open and `/clients` is fetched once.
