# First install

## One command (Ubuntu server)

The vendor runs this on the customer's VPS, not the customer
([D-197](../decisions/D-197-the-vendor-installer-is-non-interactive-and-gets-lets-encrypt.md)).
The server: Ubuntu 24.04, x86_64, 4 GB memory minimum and 8 GB recommended, 10 GB free
disk minimum and 40 GB recommended.

1. **DNS first.** Create the `A` record of the server's name (e.g.
   `patrol.example.co.id`) pointing at the server's public IP, and open TCP 80, 443 and
   9443 from the internet. The installer checks the record through public DNS before it
   changes anything and refuses (exit 2, both addresses printed) while it points
   elsewhere. An IP address or a `.local`/`.lan`/`.internal` name is refused: Let's
   Encrypt only issues for public names.
2. **Files for the secrets.** Secrets are read only from files (mode 600), never from a
   flag value, because the process list and the shell history keep those:

   ```bash
   sudo install -m 600 /dev/null /root/ghcr-token && sudo nano /root/ghcr-token   # this customer's registry token
   ```

3. **Run it.** `sudo` drops the environment, so the `GARDA_*` values go after `sudo`:

   ```bash
   REF=<release tag, or full commit id>   # what to install; see below
   curl -fsSL "https://raw.githubusercontent.com/mikbalt/garda-secure/$REF/install.sh" \
     | sudo GARDA_HOST=patrol.example.co.id GARDA_OWNER_EMAIL=owner@customer.co.id \
         sh -s -- --ref "$REF" --ghcr-token-file /root/ghcr-token --offsite /mnt/securepatrol-offsite
   ```

Every value is a flag or a `GARDA_*` variable; no prompt appears when they are given
(`sh install.sh --help` lists them, in Bahasa Indonesia like every installer message):

| Flag | Environment | Default |
|---|---|---|
| `--host` | `GARDA_HOST` | required on the first run; a public DNS name |
| `--owner-email` | `GARDA_OWNER_EMAIL` | required on the first run |
| `--owner-name` | `GARDA_OWNER_NAME` | `Pemilik` |
| `--owner-password-file` | `GARDA_OWNER_PASSWORD_FILE` | generated (24 random bytes) |
| `--acme-email` | `GARDA_ACME_EMAIL` | the owner e-mail |
| `--smtp-host`, `--smtp-port`, `--smtp-user`, `--smtp-from`, `--smtp-password-file` | `GARDA_SMTP_*` | empty (no e-mail) |
| `--ghcr-token-file` (or `--ghcr-token`) | `GARDA_GHCR_TOKEN_FILE` | required on the first run without a terminal |
| `--offsite`, `--subnet`, `--dir`, `--repo`, `--ref` | | as below |

A missing or invalid value stops the run before anything changes (exit 2) and says which.
Values that only matter on the first run (everything but `--host`, `--dir`, `--repo` and
`--ref`) are warned about and ignored on a re-run; they live in `infra/.env`.

`REF` pins the script and the source it installs to the same version. Use a release
tag; while there is none, the commit id from
`git ls-remote https://github.com/mikbalt/garda-secure.git init`. Without `--ref`
the installer warns and takes whatever the default branch holds.

The GHCR token is the per-customer GitHub `read:packages` token the vendor issues for
this customer ([D-117](../decisions/D-117-private-ghcr-per-customer-long-lived-registry-token-in-env.md));
the installer writes it to `infra/.env` (mode 600) so later updates can pull the
released images. An interactive run without it asks on the terminal; rotate it later
in the web UI.

[`install.sh`](../../install.sh) checks the server and lists every problem before it
changes anything (OS, public DNS, memory, disk, ports, Docker, inputs), installs what is
missing (git, make, openssl, jq, Docker from Docker's apt repository), clones the
repository to `/opt/securepatrol`, writes `infra/.env`, gets the Let's Encrypt
certificate ([Certificates](certificates.md)) while nothing listens on port 80, runs
`make preflight` and `make up`, waits up to 10 minutes until the app, the API and
Keycloak answer, and creates the **owner's account**. The first install builds the
images on the server, so it needs internet access (GitHub, Docker Hub, quay.io, gcr.io,
the Go and npm registries).

* **The owner account** is realm role `admin` in the first realm of `KEYCLOAK_REALMS`
  (not `platform-admin`: system update, backups and ops alerts stay with the vendor's
  operator account in V1). Its temporary password is written to
  `infra/secrets/owner-password` (mode 600, root) before the account is created; the
  summary prints it only when the output is a terminal, otherwise the file path. At the
  first sign-in the owner sets their own password and enrols OTP. A re-run finds the
  account by e-mail and never resets it, and deletes the file once the owner has set
  their own password.
* **The summary** prints the URL, the owner's e-mail and password (or the file path) and
  "Berikutnya: masuk sebagai pemilik, lalu buka Pengaturan terpandu", then the vendor's
  own steps: save `.env`, mount the backup disk.
* **Exit codes:** 0 installed; 1 failed, and running the same command again resumes;
  2 refused (usage, host checks, DNS mismatch).
* **Check only:** add `--check`. Nothing is changed.
* **Run again** after a failure or at any time: `sudo sh /opt/securepatrol/install.sh`.
  Each step checks the real thing first: `infra/.env`, the certificate, the stack's
  health, the owner account. It keeps `.env`, a valid certificate, the signer key, the
  account and all data volumes. If the database is running it first dumps to
  `infra/backups/*-install-rerun/`; these sets are never rotated away, so delete old
  ones by hand.
* **Let's Encrypt fails** (DNS not yet visible to Let's Encrypt, port 80 closed): the
  stack has not started and only `.env` exists. Fix the cause and run the same command
  again.
* **Health time-out:** the installer prints the URL that did not answer, the unhealthy
  services and their last 30 log lines, and exits 1; the re-run is the retry.
* **It does not upgrade:** the source tree is never updated ([Releases](releases.md)). A `--ref` or
  `--repo` that does not match the installed tree stops the run.
* **It refuses** to continue if data volumes exist without their `.env` (restore the
  file, [Backups](backups.md); before a clone it may be the only file in the install directory), if
  another stack or project uses the Compose name, if `--host` differs from the
  installed address, if a needed port or the stack's subnet is taken (`--subnet`),
  or with snap Docker. It does not replace an existing Docker and does not touch
  the firewall.
* **Reboot:** nothing to do. Docker starts at boot and every service has
  `restart: always`; the host agent and the renewal timer are systemd units.
* **Firewall:** ports published by Docker bypass `ufw`, so restrict them at the network
  or cloud firewall; keep port 80 open for renewals.
* **Files belong to root.** Run `make` commands with `sudo` from
  `/opt/securepatrol/infra`.
* CI runs this on `ubuntu-24.04` (`ci-installer.yml`), with a real public DNS name
  (sslip.io) and Pebble standing in for Let's Encrypt, and runs it a second time. It does
  not prove Let's Encrypt itself, port 80 reachable from the internet, a bare cloud
  image, a firewall or NAT, a physical second disk or NAS, arm64, or a small server.

## By hand

The same steps one by one, for other Linux distributions or when you want to review
`.env` before the first start.

Requirements: Linux server, Docker 24+ with Compose **v2.24+** (the app overlay uses
`!override`), `make`, `openssl`, `jq`, `git`. A **second disk or NAS share** for the
off-site backup ([Backups](backups.md)). The DNS `A` record and port 80 as in step 1 above.

```bash
git clone <repo> /opt/securepatrol && cd /opt/securepatrol/infra
make env SERVER_HOST=patrol.example.co.id
#   -> infra/.env with random secrets (chmod 600), incl. SETTINGS_ENCRYPTION_KEY.
#      Set ACME_EMAIL and GARDA_OWNER_EMAIL; review SMTP_*, ALERT_*, OFFSITE_BACKUP_REPO,
#      KEYCLOAK_REALMS / WEB_KEYCLOAK_REALMS, PLATFORM_ADMIN_REALMS.
#   Copy the whole file into your password manager (it is also in the off-site backup).
sudo mkdir -p /mnt/securepatrol-offsite      # mount the backup disk/NAS here (fstab)
export ACME_ROOT_PEM=/etc/ssl/certs/ISRG_Root_X1.pem   # becomes nginx/certs/ca.pem
sh scripts/acme.sh check && sh scripts/acme.sh issue   # Let's Encrypt, before the stack starts
make up                                      # preflight, build/start everything, configure Keycloak
make ps                                      # every service "healthy" (minio-init "exited (0)")
sh scripts/owner-account.sh                  # the owner's account; password in secrets/owner-password
```

A developer PC uses `make env SERVER_HOST=localhost`, `make dev-certs` (a dev CA, never
for a server) and `PREFLIGHT_ALLOW_LOCALHOST=1 make up`; `curl --cacert
nginx/certs/ca.pem` then trusts the stack.

* **One address:** `SERVER_HOST` is the only place the server's address is configured.
  `PUBLIC_URL`, `KEYCLOAK_PUBLIC_URL` (token issuer), `MINIO_PUBLIC_ENDPOINT` (photo
  links), the certificate SAN and the Keycloak redirect URIs all derive from it.
  Changing it on a server: a new `.env` and certificate ([Certificates](certificates.md)).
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
