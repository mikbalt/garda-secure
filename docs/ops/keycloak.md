# Keycloak: users, roles, MFA

Admin console: `https://<SERVER_HOST>/auth/admin/` (bootstrap user
`KC_BOOTSTRAP_ADMIN_USERNAME`, later your personal admin — see *Master realm
hardening*) — reachable
only from `ADMIN_ALLOW_CIDRS` (default: `10.0.0.0/8 192.168.0.0/16 127.0.0.1/32`; INF-N2). The
stack's own Docker subnet `SP_DOCKER_SUBNET` is always denied first (D-165). From
elsewhere use an SSH tunnel: `ssh -L 8081:127.0.0.1:8081 server`, then
`http://localhost:8081/auth/admin/` (the console redirects to the public URL for login;
add your VPN range to `ADMIN_ALLOW_CIDRS` if needed, then `docker compose up -d nginx`).

Each client company is a realm (`securepatrol-client1`, …). Routine user work is
done **in the web app** (*Administration → Users*, *Tablet accounts*; NFR-09, see
"User management from the web" below); the console is only needed for the
operator (`platform-admin`) and exceptional cases. By hand, in each realm:

1. **Users → Add user** for every person; set a temporary password under *Credentials*.
2. **Role mapping → Assign role**: `admin`, `supervisor`, `hr` or `client-readonly`.
3. **Platform admins** (the operator / security-company staff): role `platform-admin`,
   see below.
4. Guards do **not** need Keycloak accounts — they are created in the web app
   (*Guards*) and unlock tablets with a PIN.

Roles only count in tokens of the matching client: web roles (`admin`, `supervisor`,
`hr`, `client-readonly`, `platform-admin`) in tokens of `securepatrol-web`
(`KEYCLOAK_WEB_CLIENT`), the `device` role in tokens of `securepatrol-tablet`
(`KEYCLOAK_TABLET_CLIENT`) — [Security](security.md).

## The operator: role `platform-admin`

Notification channels (SMTP/WhatsApp credentials), ops alerts and backups are
install-wide, so a client company's `admin` cannot change them. Only users with the
realm role **`platform-admin`** can open *Settings → Channels* and *Settings → Backups*
and manage ops-alert recipients (API: `/settings/*`, `/backups/*`,
`/notifications/ops-rules`).

1. Pick the realm the operator logs in to (ideally a dedicated operator realm
   listed in `KEYCLOAK_REALMS`, otherwise the first client realm).
2. If the realm was imported before this role existed, create it:
   *Realm roles → Create role* → name `platform-admin`, then run
   `make keycloak-config` (adds it to `mfa-required`). Realm files are only imported
   when a realm is created; `infra/keycloak/realms/*.json` and the realm template
   contain the role for new installs.
3. *Users → <operator> → Role mapping → Assign role* → `platform-admin` (plus
   `admin` if the operator also manages that realm's sites). OTP is enforced
   automatically (below).
4. Set `PLATFORM_ADMIN_REALMS=<that realm>` in `.env` so a `platform-admin`
   role created by mistake in a client realm has no effect, then `make up`.
   Empty means "any trusted realm".

Never give `platform-admin` to client staff.

## MFA is enforced (INF-S2, PRD FR-AUTH-02)

`make keycloak-config` makes `admin`, `platform-admin`, `hr`, `supervisor` and
`client-readonly` composites of the role `mfa-required` and binds the browser flow `browser-mfa`
(cookie, or username + password → OTP when the user has `mfa-required`). Such users
must set up an authenticator app at their next login. Lost phone: *Users → user →
Credentials → delete the OTP credential*; the user enrols again at the next login.
`device` accounts are not asked for OTP.

**Client users (`client-readonly`) need OTP too** (TAQ-25). At the first deploy of this
rule **every existing client user, in every realm**, must set up an authenticator app at
their next sign-in: tell them before you deploy. Browsers already signed in keep working
until the session ends (30 minutes idle, 10 hours at most); to force the new rule at once,
end their sessions (*Users → Sign out*, or the Keycloak console).

## Keeping realms in sync — `make keycloak-config`

Realm JSON files are imported **only when the realm does not exist yet**. Everything
that must also reach existing realms is applied by `scripts/keycloak-config.sh`
(idempotent; `make up` and every deploy run it): web-client redirect URIs from
`PUBLIC_URL`, the MFA flow/roles, brute-force protection (client realms + master),
Indonesian login pages (default locale `id`, English selectable; Keycloak's own translations),
the `sites` user-profile attribute + mapper, the `securepatrol-admin-api` client, and
the **token role scope**: *Full scope allowed* is off on `securepatrol-web`,
`securepatrol-tablet` and `securepatrol-admin-api` (the switch is deprecated since
Keycloak 26.8, which logs a warning for every token of a client that still has it), so
web tokens carry only `admin`, `supervisor`, `hr`, `client-readonly`,
`platform-admin`, tablet tokens only `device` (+ `offline_access`), and the admin
client only its four `realm-management` roles. A realm role the app should see in
tokens must be added to the client's *Client scopes → Dedicated scope → Scope* tab
(the script does it for the roles above once they exist — re-run it after creating
`platform-admin`). The tablet client also keeps the default client scope `basic`
(claim `sub`, required by the API).
Run it by hand after changing `SERVER_HOST`, `KEYCLOAK_DEV_REDIRECTS` or a realm list:
`make keycloak-config` (or `sh scripts/keycloak-config.sh <realm>`). Other realm
changes (token lifetimes, password policy, new realm roles) are made in the console or
with `docker compose exec keycloak /opt/keycloak/bin/kcadm.sh …`.

## User management from the web (F1)

The API manages users through the Keycloak Admin REST API with one confidential
client per realm, **`securepatrol-admin-api`** (`KEYCLOAK_ADMIN_CLIENT_ID`), whose
service account holds only the `realm-management` roles `view-users`,
`query-users`, `manage-users` and `view-realm`. `make keycloak-config` creates or
repairs it in every realm and writes the client secrets to
**`infra/secrets/keycloak-admin-clients`** (`realm=secret` lines; directory 0700,
file 0644 so the API container user can read its bind-mounted copy; never
printed, git-ignored). The API reads it as the compose secret
`/run/secrets/keycloak_admin_clients` (`KEYCLOAK_ADMIN_CLIENT_SECRETS_FILE`; or
`KEYCLOAK_ADMIN_CLIENT_SECRETS=realm=secret,...`) via `KEYCLOAK_INTERNAL_URL`
(`http://keycloak:8080/auth`) and re-reads the file when a realm's secret is
missing or rejected — no restart needed after `make keycloak-config`.
`make preflight` creates the file empty on first use; until it is filled the
user pages answer 503 `kc_unavailable`.

* **Rotate a secret:** console → realm → *Clients → securepatrol-admin-api →
  Credentials → Regenerate*, then `make keycloak-config` (rewrites the file).
* **Backups:** the file is derived from Keycloak (regenerated by
  `make keycloak-config`); it need not be in the config bundle.
* Admins can create people with roles `admin`, `supervisor`, `hr`,
  `client-readonly` (never `device`; `platform-admin` only by a platform admin),
  limit them to sites, reset passwords (temporary password shown once, or an
  e-mail link — needs the realm's SMTP settings under *Realm settings → Email*),
  remove a lost authenticator (*Reset OTP*) and end sessions. Nobody can remove
  their own admin role or disable themselves.
* **Tablet accounts** (*Tablet accounts* page): `device-<name>` users with only
  the `device` role and a random 24-character password shown once — type it on
  the tablet's first login. Their e-mail is `<username>@device.invalid`
  (Keycloak's VERIFY_PROFILE refuses the password grant while a profile is
  incomplete).
  Disable the account *and* revoke the device in *Devices* when a tablet is lost.

## Site scoping (F4, D-035)

A user limited to sites gets the multi-valued user attribute **`sites`** (site
UUIDs), mapped into the access token as claim `sites` by the `securepatrol-web`
mapper *allowed sites*. `make keycloak-config` declares the attribute in the
realm's user profile (admin-only view/edit, so users cannot change it in the
account console) and creates the mapper. Set it from the web user page; empty =
the whole realm. Changes apply at the user's next token refresh (≤ 15 min).

## Master realm hardening

The master realm is the Keycloak super-admin; it is never used by the app.

1. Brute-force protection is switched on by `make keycloak-config`.
2. **Automation client first** (so the script keeps working once the admin has OTP):
   master realm → *Clients → Create* `securepatrol-automation`, *Client authentication*
   ON, *Service accounts* ON, standard flow and direct access OFF → *Service account
   roles → Assign role* `admin` → *Credentials*: copy the secret into `.env`
   (`KEYCLOAK_AUTOMATION_CLIENT_ID=securepatrol-automation`,
   `KEYCLOAK_AUTOMATION_CLIENT_SECRET=…`), run `make keycloak-config` to verify.
3. **Personal admin with OTP:** Keycloak 26 creates the bootstrap user
   (`KC_BOOTSTRAP_ADMIN_USERNAME`) as a *temporary* admin (console banner) and only on
   the very first start. Create a personal admin in the master realm (*Users → Add
   user*, role `admin`, *Required user actions → Configure OTP*), log in with it, scan
   the QR code, keep a second, sealed break-glass admin with OTP, then delete the
   temporary bootstrap admin. Installations upgraded from Keycloak 24 keep their old
   `admin` user (not marked temporary): give it OTP or replace it the same way. The
   `KC_BOOTSTRAP_ADMIN_*` values in `.env` are then no longer valid logins; that is
   fine once the automation client (step 2) is configured.
4. **Lost all admin access:** stop Keycloak and create a new temporary admin with the
   same configuration as the service:
   `docker compose stop keycloak && docker compose run --rm keycloak bootstrap-admin user --username tmp-admin --password:env KC_BOOTSTRAP_ADMIN_PASSWORD --no-prompt && docker compose up -d keycloak`
   (or `bootstrap-admin service --client-id tmp-automation --client-secret:env …`), log
   in, repair, delete it again.

## Adding a client company (new realm)

```bash
cd infra/keycloak && ./new-realm.sh securepatrol-client3 "PT Contoh"
```
The file gets the redirect URI `https://<SERVER_HOST>/*` (JSON-safe, via jq). Add the
realm to `KEYCLOAK_REALMS` and `WEB_KEYCLOAK_REALMS` in `.env`, then `make up`
(Keycloak imports new realm files on start, existing realms are untouched;
`keycloak-config` then sets redirect URIs and enforces MFA).

## Keycloak 26 settings (INF-D8, D-034)

Keycloak (`quay.io/keycloak/keycloak:26.x`, pinned by tag and digest) runs `start`
(production mode) on plain HTTP behind nginx under `/auth`:

| Setting | Value | Why |
|---|---|---|
| `KC_HOSTNAME` | `KEYCLOAK_PUBLIC_URL` (`https://<SERVER_HOST>/auth`) | Hostname v2, full URL. It is the token issuer for **every** request — also for the API's back-channel calls to `http://keycloak:8080/auth` (JWKS, admin client). `KC_HOSTNAME_BACKCHANNEL_DYNAMIC` stays off; the admin console uses the same URL. |
| `KC_HTTP_ENABLED` / `KC_HTTP_RELATIVE_PATH` | `true` / `/auth` | TLS ends at nginx; nginx proxies `/auth/` unchanged. |
| `KC_PROXY_HEADERS` | `xforwarded` | nginx overwrites `X-Forwarded-For/Proto/Host/Port` and drops a client-supplied `X-Forwarded-Prefix`. |
| `KC_PROXY_TRUSTED_ADDRESSES` | `SP_DOCKER_SUBNET`, `127.0.0.1` | Forwarded headers count only from the stack network (nginx). |
| `KC_HEALTH_ENABLED` / `KC_METRICS_ENABLED` | `true` | Served on the **management port 9000**, path `/auth/health/ready`, `/auth/metrics` (the management port inherits `/auth`). Port 9000 is neither published nor proxied; the container healthcheck and Prometheus (`keycloak:9000`) use it. Port 8080 answers 404 for both. |
| `KC_BOOTSTRAP_ADMIN_USERNAME` / `_PASSWORD` | `.env` | Temporary master admin, created only on the very first start (Keycloak 24: `KEYCLOAK_ADMIN*`; preflight rejects the old names). |

Keycloak opens its ports while it is still migrating or importing; only
`/health/ready` says it serves requests (the healthcheck uses it, `start_period` 3 min).
The stock image re-augments itself for the build options (`KC_DB`, health, metrics)
on every start (~30 s); no custom image is built.

Token contract the API, web app and tablets rely on (checked by
`scripts/keycloak-smoke.sh` in CI): access tokens with `typ: Bearer`, `azp` = the
client, `sub` (client scope `basic`), realm roles in the flat claim `roles` (client
mapper *realm roles (flat)*, limited by the client's role scope — [above](#keeping-realms-in-sync--make-keycloak-config)), the web
claim `sites`, issuer `KEYCLOAK_PUBLIC_URL/realms/<realm>`. Tablets use the password
grant with `scope=openid offline_access` (direct access grants only on
`securepatrol-tablet`); Keycloak 26 answers wrong credentials with HTTP 400 (24: 401)
— the tablet app treats both as "bad credentials". Offline refresh tokens now carry an
`exp` (= offline session idle, 30 days).

## Upgrading Keycloak (24 → 26, and every later 26.x release)

Every Keycloak release migrates its database schema **automatically and one way** on
its first start; an older Keycloak cannot open a migrated database. Test on a copy
first ([Backups](backups.md#full-restore-drill-disaster-recovery--4-h) restore drill on a spare machine with a production dump), then:

1. **Announce a short logins freeze** (5–10 min). Tablet offline tokens survive
   (offline sessions live in the database); from 24, web users have to log in again
   (Keycloak 24 kept online sessions in memory — from 26 on they are persisted and
   survive later upgrades). Tablets keep working offline anyway.
2. **Back up:** `make backup-db` (the deploy script does it too: `pre-<version>-…`).
   Note the folder — it holds `keycloak.dump`, the rollback point.
3. **`.env` (24 → 26 only):** rename the bootstrap admin variables —
   `sed -i 's/^KEYCLOAK_ADMIN=/KC_BOOTSTRAP_ADMIN_USERNAME=/; s/^KEYCLOAK_ADMIN_PASSWORD=/KC_BOOTSTRAP_ADMIN_PASSWORD=/' .env`
   (`make preflight` fails until this is done). Nothing else in `.env` changes.
4. **Deploy** the release that contains the new image (`scripts/deploy.sh vX.Y.Z` or
   `make up`). The first start takes longer (schema migration; with very large
   session tables Keycloak may log `CREATE INDEX` statements and create them in the
   background). `docker compose logs -f keycloak` shows the progress; the deploy
   waits until the healthcheck is green and then runs `make keycloak-config`, which
   switches *Full scope allowed* off, adds the role scope mappings and the tablet's
   `basic` scope.
5. **Check:**
   * `sh scripts/keycloak-smoke.sh <realm>` for every realm — discovery issuer, the
     API's admin client, a tablet password grant + offline refresh, a web login with
     PKCE incl. the `sites` and `client_org` claims, and the OTP prompt for staff and
     client users (it creates temporary users and deletes them again);
   * a real web login with OTP, *Administration → Users* lists users, one tablet
     syncs (no re-login needed);
   * Grafana / Prometheus: target `keycloak` up (`keycloak:9000`);
   * `docker compose logs keycloak | grep -i -E 'warn|error'` — no warnings about
     unknown options or *Full scope allowed*.
6. **Rollback** (only if the checks fail and cannot be fixed forward) — the old image
   plus the pre-upgrade dump, never the old image on the migrated database:
   1. `git checkout --detach refs/tags/<previous>` (its compose file has the old image);
      for 24 rename the two `.env` variables back to `KEYCLOAK_ADMIN*`;
   2. `RESTORE_FRESH=1 RESTORE_CONFIRM=keycloak sh scripts/restore-db.sh keycloak backups/<time>-pre-…/keycloak.dump`
      (stops Keycloak, empties the schema so no table of the newer version survives,
      restores in one transaction, starts the old image);
   3. `scripts/deploy.sh <previous>` (or `make up`), then `make keycloak-config`.

   Password changes, OTP enrolments, new users and sessions since the upgrade are lost.

Rehearsal of this procedure on a copy (24 → 26, done 2026-11-23, TAQ-11): [rehearsal-taq-11.md](../rehearsal-taq-11.md).

PostgreSQL majors (16 → 17) likewise need a planned dump/restore migration, and the
API image's `pg_dump` (`postgresql16-client`) must be upgraded with the server.
