---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-169 - A site-limited user sees no Audit menu item
- **Status.** accepted (2026-12-22, TAQ-119). No API change.
- **Context.** `GET /audit` answers 403 `audit_site_limited` to a user with a `sites` claim, because audit rows
  have no site (D-092). The sidebar still showed the Audit item to such an admin, who then got the translated
  403 and a retry button that could never succeed.
- **Decision.** A nav item can be `realmWide`; the sidebar hides it when `/me` says `sites_restricted`. Audit is
  the only such item. The `/audit` route and its 403 stay as they are, so a typed URL still gets the message.
- **Test.** `web/src/components/Layout.test.tsx` renders the shell for a realm-wide and a site-limited admin.
