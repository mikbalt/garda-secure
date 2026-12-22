# First install

## One command (Ubuntu server)

On a new Ubuntu 24.04 server (x86_64, 4 GB memory minimum and 8 GB recommended,
10 GB free disk minimum and 40 GB recommended), with the DNS record for the server
already pointing at it (or use its IP address):

The vendor runs this on the customer's VPS, not the customer.

```bash
REF=<release tag, or full commit id>   # what to install; see below
GHCR_TOKEN=<this customer's registry token>   # issued by the vendor; see below
curl -fsSL "https://raw.githubusercontent.com/mikbalt/garda-secure/$REF/install.sh" \
  | sudo sh -s -- --ref "$REF" --host patrol.example.co.id --ghcr-token "$GHCR_TOKEN" \
      --offsite /mnt/securepatrol-offsite
```

`REF` pins the script and the source it installs to the same version. Use a release
tag; while there is none, the commit id from
`git ls-remote https://github.com/mikbalt/garda-secure.git init`. Without `--ref`
the installer warns and takes whatever the default branch holds.

`--ghcr-token` is required on a first install (an interactive run asks for it; a
`curl | sudo sh` run without it stops). It is the per-customer GitHub
`read:packages` token the vendor issues for this customer ([D-117](../decisions/D-117-private-ghcr-per-customer-long-lived-registry-token-in-env.md));
the installer writes it to `infra/.env` (mode 600) so later updates can pull the
released images. A re-run ignores the flag; rotate the token in the web UI.

[`install.sh`](../../install.sh) checks the server and lists every problem before it
changes anything, installs what is missing (git, make, openssl, jq, Docker from
Docker's apt repository), clones the repository to `/opt/securepatrol`, then runs
`make env`, `make certs`, `make preflight` and `make up`, and waits until the app,
the API and Keycloak answer. The first install builds the images on the server, so it needs
internet access (GitHub, Docker Hub, quay.io, gcr.io, the Go and npm registries).
When it finishes it prints what is left to do by hand: save `.env`, trust the CA on
devices, create users, mount the backup disk.

* **Check only:** add `--check`. Nothing is changed.
* **Run again** after a failure or at any time: `sudo sh /opt/securepatrol/install.sh`.
  It keeps `infra/.env`, the certificate, the signer key and all data volumes. If
  the database is running it first dumps to `infra/backups/*-install-rerun/`; these
  sets are never rotated away, so delete old ones by hand.
* **It does not upgrade:** the source tree is never updated ([Releases](releases.md)). A `--ref` or
  `--repo` that does not match the installed tree stops the run.
* **It refuses** to continue if data volumes exist without their `.env` (restore the
  file, [Backups](backups.md); before a clone it may be the only file in the install directory), if
  another stack or project uses the Compose name, if `--host` differs from the
  installed address, if a needed port or the stack's subnet is taken (`--subnet`),
  or with snap Docker. It does not replace an existing Docker and does not touch
  the firewall.
* **Firewall:** open TCP 80, 443 and 9443 to the devices. Ports published by Docker
  bypass `ufw`, so restrict them at the network or cloud firewall.
* **Files belong to root.** Run `make` commands with `sudo` from
  `/opt/securepatrol/infra`.
* CI runs this on `ubuntu-24.04` (`ci-installer.yml`). It does not prove a bare
  cloud image, real DNS, Let's Encrypt ([Certificates](certificates.md#public-certificate-lets-encrypt--production-tls)), a firewall or NAT, a physical second
  disk or NAS, arm64, or a small server.

## By hand

The same steps one by one, for other Linux distributions or when you want to review
`.env` before the first start.

Requirements: Linux server, Docker 24+ with Compose **v2.24+** (the app overlay uses
`!override`), `make`, `openssl`, `jq`, `git`. A **second disk or NAS share** for the
off-site backup ([Backups](backups.md)).

```bash
git clone <repo> /opt/securepatrol && cd /opt/securepatrol/infra
make env SERVER_HOST=patrol.example.co.id   # or the server's LAN IP, e.g. 192.168.10.5
#   -> infra/.env with random secrets (chmod 600), incl. SETTINGS_ENCRYPTION_KEY.
#      Review it: SMTP_*, ALERT_*, OFFSITE_BACKUP_REPO, KEYCLOAK_REALMS /
#      WEB_KEYCLOAK_REALMS, PLATFORM_ADMIN_REALMS.
#   Copy the whole file into your password manager (it is also in the off-site backup).
sudo mkdir -p /mnt/securepatrol-offsite      # mount the backup disk/NAS here (fstab)
make certs                                   # private CA + server certificate for SERVER_HOST
make up                                      # preflight, build/start everything, configure Keycloak
make ps                                      # every service "healthy" (minio-init "exited (0)")
```

* **One address:** `SERVER_HOST` (DNS name or IPv4) is the only place the server's
  address is configured. `PUBLIC_URL`, `KEYCLOAK_PUBLIC_URL` (token issuer),
  `MINIO_PUBLIC_ENDPOINT` (photo links), the certificate SAN and the Keycloak redirect
  URIs all derive from it. Changing it later: edit `SERVER_HOST`, `make certs`
  (a new CA if the name changes — devices must trust it again), `make up`.
* **`make preflight`** (run by `make up` and every deploy) refuses to start with
  `change_me` values, secrets shorter than 32 characters or not URL-safe
  (`openssl rand -hex 32`), reused secrets, URLs that do not match `SERVER_HOST`,
  a certificate whose SAN/key/CA does not match, an expired certificate or a
  world-readable `.env`.
* `COMPOSE_FILE` in `.env` lists `docker-compose.yml` (infrastructure),
  `docker-compose.app.yml` (api, worker, web, TLS nginx) and `docker-compose.ops.yml`
  (monitoring, off-site backup), so plain `docker compose …` commands act on the
  whole stack.
* With `VERSION=dev` (default) `make up` builds the api/worker, web and
  backup-offsite images locally; with a release version it only pulls ([Releases](releases.md)).
* Install the **CA certificate** on every tablet and admin PC ([Certificates](certificates.md)) — otherwise the
  browser blocks the login page and photo links (`:9443`).

## WhatsApp Cloud token (vendor)

SOS alerts reach phones only through WhatsApp or e-mail, and the customer's admin
cannot set up channels (`platform-admin` only). Without this step an SOS rule saves
fine but never delivers: *Riwayat notifikasi* shows "Pengiriman WhatsApp gagal. Coba
lagi atau hubungi vendor. Saluran belum diatur." Do it during the install, before
handing over.

1. **Before you go on site, check the credentials from your own laptop** (Go and
   bash). In Meta Business Manager, get the permanent system-user **access token**,
   the business number's **phone number ID**, and the name and language of an
   **approved template** with one body variable (e.g. `GARDA: {{1}}`). Then run the
   TAQ-7 smoke test for WhatsApp only. It sends one real message:

   ```bash
   cd backend
   WA_SMOKE_TOKEN=... WA_SMOKE_PHONE_ID=... WA_SMOKE_TO=+62812... \
   WA_SMOKE_TEMPLATE=garda_alert WA_SMOKE_TEMPLATE_LANG=id \
     go test -tags smoke -run TestSmokeWhatsApp -count=1 -v ./internal/notification
   ```

   Pass = `--- PASS: TestSmokeWhatsApp` and the message arrives. A failure names
   Meta's error (401/190 = bad or expired token, 132001 = unknown template name or
   language). [Notifications](notifications.md#pre-release-live-alert-smoke) has the details.
2. **On the customer's server**, put the values in `infra/.env` (the file is
   chmod 600 and goes into the off-site backup; never commit it):

   ```bash
   WHATSAPP_API_TOKEN=<access token>
   WHATSAPP_PHONE_NUMBER_ID=<phone number ID>
   WHATSAPP_TEMPLATE_NAME=garda_alert
   WHATSAPP_TEMPLATE_LANG=id
   ```

   Then `sudo make restart` in `/opt/securepatrol/infra`. The `api` and
   `notification-worker` read `.env` only at start. A value saved in
   *Pengaturan → Kanal pengiriman* overrides `.env` field by field, so leave that
   page empty unless you mean to replace the token there.
3. **Check it on the server.** Sign in as `platform-admin` and open *Pengaturan →
   Kanal pengiriman → Kirim pesan WhatsApp uji coba* to your own phone. Then fire
   one test SOS at a site with a WhatsApp rule. The *Riwayat notifikasi* row must
   turn *Terkirim*. If it shows "Pengiriman WhatsApp gagal…", the cause is in the
   worker log: `sudo make logs | grep "delivery failed"` shows `reason`,
   `provider_status` and `provider_code` (Meta's error code). The token and the
   message text are never logged.

When Meta rotates or revokes the token, repeat steps 2 and 3.


## Database roles (INF-S4)

The Postgres init script creates, on the **first start of an empty volume**:
`securepatrol_app` (`APP_DB_USER`; owns only the app DB; used by api/worker),
`keycloak` (`KC_DB_USER`; owns only the Keycloak DB) and `sp_monitor` (`pg_monitor`,
for the exporter). `POSTGRES_USER` (default `postgres`) is the superuser — admin and
restore only.

* The app role owns the app database and (PostgreSQL 15+) its `public` schema, so the
  API runs all migrations as that role on start: extensions (`pgcrypto`, `uuid-ossp`),
  tables, functions and triggers.
* The `audit_log` append-only trigger (migration 005) rejects UPDATE, DELETE and
  TRUNCATE for **every** role, the app role included ([Security](security.md)).
* The worker dumps the Keycloak database with the `KC_DB_USER` credentials
  (`BACKUP_KEYCLOAK_DATABASE_URL`, set in `docker-compose.app.yml`; [Backups](backups.md)).

**Owner / runtime split (D-071).** The migrations run as the owner `securepatrol_app`
(`MIGRATION_DATABASE_URL`, API only). api and worker run as `sp_runtime`
(`SP_RUNTIME_DB_PASSWORD`): table DML, no ownership, no DDL, no write to the chain tables
and cannot disable their triggers. `sp_signer` (`SP_SIGNER_DB_PASSWORD`) is the signer's
role ([Signer service](signer.md)). A volume that has the app role but not these two (created
before TAQ-56): `make db-roles` (creates both from `.env`, applies the grants; idempotent),
**then** deploy. Migration 013 grants to the roles at startup; tables added by later
migrations are granted to `sp_runtime` through default privileges. Restores run as the
superuser; run `make db-roles` after restoring into a fresh volume.

A volume created before this change still has the old single superuser. Migrate it
once: with the **old** `.env`, `make backup-db`; then `docker compose down`, remove the
volume (`docker volume rm infra_pgdata`), switch to the new `.env`, `docker compose up -d
postgres`, and restore both dumps with `scripts/restore-db.sh app …/securepatrol.dump`
and `scripts/restore-db.sh keycloak …/keycloak.dump`; finally `make up`.
