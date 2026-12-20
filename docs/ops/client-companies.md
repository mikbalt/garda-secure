# Client companies inside one vendor (TAQ-25)

`VENDOR_REALM` in `.env` names the security company's own realm. Empty = off (the
`/clients` API answers `clients_disabled`). To set it: the realm must be in
`KEYCLOAK_REALMS`, `PLATFORM_ADMIN_REALMS` must be exactly that realm (create a
`platform-admin` account there first), then `make preflight && make up`. The API does
not start on either mistake.

**Before setting it on a realm that has client users:** every `client-readonly` user of
the vendor realm without a `sites` attribute sees **nothing** once it is set; users with
site IDs keep exactly those. Bind each one to its client (below), and check that no list
spans two customers.

## Client users

A client user is a vendor-realm account whose **only** role is `client-readonly`, bound to
one client company by the attribute `client_org`. Until the web screens ship, create and
change them with the API (`POST /users`, `PUT /users/:id`, see `docs/api.md`) as a vendor admin
with access to every site:

* `"client_org": "<client uuid>"` without `sites` = every site of that client, new ones
  included (stored as `by-client`). With `sites` = only those, all of the same client.
* `"client_org": ""` unbinds the account. A vendor-realm `client-readonly` account cannot
  be saved without a client (`client_org_required`); disabling it always works.
* Create these accounts through the API, not in the Keycloak console: the API checks that
  the sites belong to the client.
* Client users do not see employee ID numbers (screens, CSV / Excel exports). The monthly
  recap e-mail and WhatsApp text have none for any site, whoever receives it; staff take
  IDs from the *Reports* export.
* A client company is a third party. Check that giving it guard names, attendance and
  patrol records is lawful under UU PDP (contract, notice to guards) **before** creating
  its first login. This check is the owner's; the software does not make it.

**Vendor staff see every client** (D-104): `admin`, `supervisor` and `hr` of the vendor realm
see the sites, guards, tablets, records, exports and (admins) the audit log of **every**
realm, and get their pushes. This starts as soon as the release with D-104 runs with
`VENDOR_REALM` set, so check who holds those roles there first. To narrow one person, set
their `sites` attribute (*Users* in the web). A tablet is still only assigned to a site of
its own realm, and users and tablet accounts are still managed inside each realm: keep a
vendor `admin` account in every client's own realm (choice A).

**When a vendor staff member leaves or loses a role**, change the account in *Users* in the
web: that also logs them out and updates who gets pushes. A change made only in the Keycloak
console does not reach the API: their browser or phone keeps getting the pushes of **every**
client (SOS and incidents included) until the stored snapshot is 30 days old. After a console
change, delete it:
`docker compose exec postgres psql -U <POSTGRES_USER> -d <POSTGRES_DB> -c "DELETE FROM push_users WHERE keycloak_realm = '<vendor realm>' AND username = '<user>';"`
The API does not ask Keycloak when it sends: an SOS push must not depend on that answer, and
a shorter age limit would silently stop pushes to staff who rarely open the dashboard.

* **New clients live inside the vendor realm** (choice H): create them without `home_realm`.
  Do not add a realm per new client; existing client realms stay as they are.
* `GET /clients/preview?home_realm=<realm>` first, then `POST /clients`: a client with its
  own realm takes **all** of that realm's sites. Do not do this for a realm that holds two
  customers (the preview lists the distinct `client_id` texts).
* A site's client cannot be changed once anything references the site. A **wrong
  assignment on a used site** is corrected by the operator in the database (record why and
  who in your change log; the audit log does not see it):
  `docker compose exec postgres psql -U <POSTGRES_USER> -d <POSTGRES_DB> -c "UPDATE sites SET client_org_id = '<client uuid>' WHERE id = '<site uuid>'"`
* A client created with the **wrong `home_realm`** cannot be edited or deleted through the
  API. The operator removes it in the database and creates it again (record why and who;
  client users bound to the old ID see nothing until rebound):
  `docker compose exec postgres psql -U <POSTGRES_USER> -d <POSTGRES_DB> -c "BEGIN; UPDATE sites SET client_org_id = NULL WHERE client_org_id = '<client uuid>'; DELETE FROM client_orgs WHERE id = '<client uuid>'; COMMIT;"`
* Ops alert `ops_tenancy_inconsistent` (daily, platform-admin ops rules) / API log "client company data is inconsistent":
  `VENDOR_REALM` or `KEYCLOAK_REALMS` was changed after sites were grouped. If
  `VENDOR_REALM` is some client's own realm, client companies are off until it is fixed.
* Never set `VENDOR_REALM` back to empty, or roll images back, without [Releases](releases.md#release--rollback) step 0.
* **A client's contract ends:** hand over proof packs and bundles; revoke or move its
  tablets after they have synced and delete future shifts; deactivate its sites, then the
  client (`PATCH /clients/:id/deactivate`). If it has its own realm, also **disable every
  client-held login there** (any role) in Keycloak: an older release knows nothing about
  inactive clients, and this survives a rollback. Disable the whole realm only once vendor
  staff can see its sites from the vendor realm (not yet), after the tablets are revoked.
  If it lives in the vendor realm, **disable its logins there too**: a `client-readonly` user
  limited by site IDs and without `client_org` keeps reading the history of those sites,
  deactivated or not. Delete the `push_users` rows of users disabled in the console.
