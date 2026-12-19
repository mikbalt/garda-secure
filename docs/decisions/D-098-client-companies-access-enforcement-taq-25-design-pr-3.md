---
status: Accepted
date: 2026-12-08
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-098 - Client companies: access enforcement (TAQ-25, design PR 3)
- Status: accepted 2026-12-08. No migration. Takes effect only with `VENDOR_REALM` or a `client_org` claim (no product path issues
  the claim yet), a client with its own realm, or a deactivated client.
- The access table of the design section 2 is resolved once per request into the `Scope` of D-094; a failed read fails the request.
  The principal drops every role but `client-readonly` when the token carries `client_org`. `GET /me` returns the effective values.
- Push targets are filtered by the same table in SQL when sending, against current client data, so an old snapshot cannot cross
  clients. "Nothing" is stored as `sites = '{}'`, `all_client_sites = false`. `all_client_sites` is true for a `by-client` user of an
  active client of their realm even before it has a site, and false for another realm's client. The push SQL has no realm check
  of its own on that flag: design PR 4, which sends across realms, must not rely on it alone.
- `GET /clients/preview` refuses a realm exactly as `POST /clients` does.
- A client is deactivated only after all its sites, and only with no active tablet or future shift on any of them: D-060 checks
  that when a site is deactivated, but a deactivated site can still be given both afterwards (found in review). The writers check
  the client inside their own transaction, holding its row, so a concurrent request cannot slip one in. Then 409 `client_inactive` refuses new or reactivated sites, assignment, tablet
  assignment and new shifts or templates; revoking tablets and disabling templates stay possible.
- Added to the design's list of refusals: `PUT /shifts/:id`, an update that leaves a template active, and `PUT /sites/:id/client`
  into an inactive client.
- The shift generator skips every deactivated site, not only those of inactive clients.
- Vendor staff still see only their own realm; seeing every client is design PR 4 (owner choices C and G).
