---
status: Accepted
date: 2026-12-09
supersedes: []
superseded_by: []
amends: [D-108]
amended_by: []
---
# D-113 - Client companies: web screens and the login-page realm leak fix (TAQ-25, design PR 6)
- **Date:** 2026-12-09 · **Status:** Accepted (PR #134, merged). Supersedes the "not built" note at the end of D-108. No migration.
- The admin dashboard gets a Settings → Client companies tab for the day-to-day moves vendor admins did only through
  the API until now (list, create, rename, activate / deactivate; D-097). A new-location modal shows a visible
  `client_org` picker for unrestricted vendor admins (`/clients` 403 / 409 hides it for everyone else). The Users page
  binds a `client-readonly` user to one client company (I4), and the site-scope picker gains a third
  "All locations of this client" option (`sites=['by-client']`, D-108 I5).
- **Realm-list leak (TBD #1, owner picked option a).** `/config.js` publishes every realm in `KEYCLOAK_REALMS` as
  options on the login picker; with TAQ-25 that list would enumerate every dedicated-realm customer. The operator trims
  `KEYCLOAK_REALMS` to the vendor realm only; dedicated-realm customers reach their own login by deep link
  `https://<host>/?realm=<realm-id>`. `resolveRealm` reads `?realm=` first, accepts any URL-safe slug (Keycloak enforces
  authentication for that realm, so unlisted realms stay safe to accept) and skips the picker; `LoadingScreen` shows
  "Signing in to: <realm label>" while Keycloak initialises, so a user who followed a deep link sees which organisation
  will authenticate them. No distribution UI for the deep link is built (vendors send it per client, like a VPN link).
- **Tablet picker (TBD #2, Architect default).** Site options whose `keycloak_realm` differs from the tablet's are
  rendered disabled with the inline reason "another organisation", instead of the 409 `device_realm_mismatch` surprise
  (I3, D-104).
- **Trust boundary.** The UI never reveals which realms exist beyond `config.realms`. An invalid `?realm=` id lets
  Keycloak return its own error; `FullScreenMessage` recovery buttons use translated labels, never the realm id.
- **Alternatives considered.** (a) Ship as one big page with a settings sub-shell — rejected: the existing tabbed
  Settings shell keeps review small. (b) Keep the picker and accept the disclosure — rejected: a login page scrape would
  leak the customer list, which the owner refused. (c) Auto-group existing sites by the free-text `client_id` label —
  already rejected by D-097; the label stays a display hint.
- **Consequences.**
  - Operator-facing: before TAQ-25 enable, trim `KEYCLOAK_REALMS` to the vendor realm and hand each dedicated-realm
    customer their `?realm=<id>` link. The entrypoint comment of `web/docker-entrypoint.d/40-securepatrol-config.sh`
    spells this out.
  - Demo mock gains `/clients` CRUD + preview so the Clients tab works in `npm run dev:demo`.
  - PR 7 (enable guide + rehearsal) remains open; this PR does not touch it.
- **References.** `web/src/pages/settings/ClientsTab.tsx`; `web/src/pages/Settings.tsx`;
  `web/src/pages/settings/SiteModal.tsx`; `web/src/pages/users/UserCreateModal.tsx`,
  `web/src/pages/users/UserDrawer.tsx`, `web/src/pages/users/UserFields.tsx`;
  `web/src/pages/settings/DevicesTab.tsx`; `web/src/keycloak.ts`;
  `web/src/bootstrap/{Bootstrap,RealmPicker}.tsx`; `web/src/types/{index,people}.ts`;
  `web/src/demo/{mockApi,world}.ts`; `web/public/config.js` +
  `web/docker-entrypoint.d/40-securepatrol-config.sh`; `web/src/i18n/{en,id,admin.en,admin.id,users.en,users.id}.ts`.
