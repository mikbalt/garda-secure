---
status: Accepted
date: 2026-12-08
supersedes: []
superseded_by: []
amends: []
amended_by: [D-145]
---
# D-097 - Client companies: schema, VENDOR_REALM, grouping of sites (TAQ-25, design PR 2)
- Status: accepted 2026-12-08. Migration 017 (with down script). Builds `docs/design-taq-25-multi-client.md`; **no access rule changes**.
- `client_orgs`, `sites.client_org_id`, `push_users.client_org_id` / `all_client_sites` (written from design PR 3 on). No record, chain
  or signed table changes; a test applies 017 and its down script to signed data and compares them byte for byte.
- `VENDOR_REALM` (empty = off). The API refuses to start unless it is in `KEYCLOAK_REALMS` and `PLATFORM_ADMIN_REALMS` is exactly it;
  `preflight.sh` mirrors both. The worker only logs the mistake, so a config typo never stops SOS delivery by itself. When it equals a
  client's `home_realm`, it counts as unset.
- Stored data that breaks the rules is logged, counted in `sp_tenancy_errors` (alert `TenancyDataInconsistent`), never fatal.
- `/clients` (list, preview, create, rename) and `PUT /sites/:id/client` are for vendor admins without a `sites` claim. A new site gets
  the client whose own realm it is in. A client once set cannot be changed or cleared while any table with a `site_id` has a row of the
  site (owner choice D, default "refuse"); the tables are read from the catalog.
- Added to the design: `GET /clients/preview?home_realm=`, so the effect of a home realm is visible before the irreversible create.
- Rollback across a migration no longer restores the pre-deploy dump (it loses newer records and signed heads, D-071): run the down
  script and set `schema_migrations.version`. Runbook §7 and the `deploy.sh` failure message say so.
