# Backups and restore (NFR-07, INF-B1–B6)

**Targets:** RPO **24 h** (at most one day of data lost), RTO **4 h** (service back on
replacement hardware within four hours, given the off-site disk and the secrets).

| Layer | What | Where | Kept | Alert |
|---|---|---|---|---|
| Daily dump (worker, `BACKUP_HOUR` in `BACKUP_TZ`, also *Settings → Backups → Back up now*) | app DB + Keycloak DB (`pg_dump -Fc`) | MinIO bucket `MINIO_BUCKET_BACKUPS` (versioned): `postgres/securepatrol-<UTC time>.dump`, `keycloak/keycloak-<UTC time>.dump` | `BACKUP_RETENTION_DAYS` (35 d), old versions +7 d | `BackupStale` > 26 h; ops alerts `ops_backup_failed`, `ops_backup_stale` |
| Off-site (`backup-offsite`, `OFFSITE_SCHEDULE`, default 03:30) | backups bucket, **photos** bucket, config bundle (`.env`, `nginx/certs` incl. CA key, realm files) | restic repo on `OFFSITE_BACKUP_REPO` (encrypted with `OFFSITE_RESTIC_PASSWORD`) | 30 daily + 12 monthly; `restic check` monthly | `OffsiteBackupStale`, `OffsiteBackupFailed`, `OffsiteCheckFailed`, `OffsiteMetricMissing` |
| Pre-deploy (`scripts/deploy.sh`, `make backup-db`) | app DB + Keycloak DB | `infra/backups/<time>-<label>/` | newest 10 | — |

Daily dump details:
* `BACKUP_TZ` (default `Asia/Jakarta`) is independent of the container `TZ`.
* The Keycloak database is included because `docker-compose.app.yml` sets
  `BACKUP_KEYCLOAK_DATABASE_URL` for the worker (`KC_DB_USER`, the Keycloak DB owner).
  The dump is listed as `keycloak_object_key` in *Settings → Backups*. Outside this
  Compose stack, set it yourself (`postgres://<user>:<password>@postgres:5432/keycloak?sslmode=disable`)
  or run `make backup-db` after user changes.
* Each dump is limited by `BACKUP_TIMEOUT` (default `1h`). The database password is
  passed to `pg_dump` via `PGPASSWORD`, never on the command line. The image's
  `pg_dump` matches the PostgreSQL 16 server.
* A failed backup raises the ops alert `ops_backup_failed`; no successful backup for
  26 h raises `ops_backup_stale` (once a day) and the `BackupStale` alert. Backups left
  "running" by a crashed worker are marked failed automatically when the worker
  restarts.
* *Back up now* and the backup list need role `platform-admin`.

Off-site and secrets:
* `OFFSITE_BACKUP_REPO` must be a different physical disk or a NAS (preflight warns if
  it is on the Docker data disk). For a copy outside the building, rotate two USB disks
  weekly (each its own restic repo) or sync the repo to a second site.
* Without `OFFSITE_RESTIC_PASSWORD` the off-site copy is unreadable, and without
  `SETTINGS_ENCRYPTION_KEY` saved SMTP/WhatsApp secrets are — keep `.env` in the
  password manager.
* Manual runs: `make offsite-backup`, `make offsite-check`, `make offsite-snapshots`.
* The job copies the buckets with `rclone sync` (D-107). If a bucket or the config bundle cannot be
  copied, the run still snapshots the rest, reports failure and prunes nothing; for a failed bucket,
  staging keeps what it had. Read `docker compose logs backup-offsite` and fix the cause. Licences and the source notice of what the
  image contains: `docker compose exec backup-offsite cat /usr/share/licenses/NOTICE`.
* A disk or share mounted on that path while the stack runs (or late at boot) is
  seen by the job without a restart. The scheduled job never creates a repository
  (D-168): on a new or empty disk, or with the disk not mounted, it fails and
  `OffsiteBackupFailed` fires. Mount the disk, then run `make offsite-backup` once by
  hand; that run creates the repository. A wrong `OFFSITE_RESTIC_PASSWORD` also fails
  the run and leaves the repository alone.

**Encryption at rest (INF-B6):** put `/var/lib/docker` (database, photos, dumps) and
the backup disk on LUKS-encrypted volumes (`cryptsetup luksFormat`, unlock at boot
with a key file on the root disk or a passphrase via console/Clevis-Tang). restic
encrypts its repository itself; `.env` and `nginx/certs/*-key.pem` are mode 600.

## Status in the web app (*Settings → System status*)

For the operator (`platform-admin`, limited by `PLATFORM_ADMIN_REALMS`); a client
company's `admin` cannot open it. It only reads, it starts nothing. Set
`PLATFORM_ADMIN_REALMS` to the operator's realm ([Keycloak](keycloak.md#the-operator-role-platform-admin)): while it is empty, a
`platform-admin` role granted in any realm opens it.

| Item | Comes from | "Unknown" or "none" means |
|---|---|---|
| Running version | `VERSION`, the image tag Compose runs (`deploy.sh` sets it) | `dev`: the images were built on this server (installer, `make up`), so there is no release number. `git -C /opt/securepatrol log -1` shows the source |
| Newest release | the highest `vX.Y.Z` tag of the repository, asked from `api.github.com` when the page is opened (cached 6 h) | no tag yet, no way out to the internet, or `UPDATE_CHECK_URL=off`. A tag is not proof that its release build passed: check the *CD* run before deploying ([Releases](releases.md)) |
| Database backup | the `backups` table (daily dump and *Back up now*; not the pre-deploy dumps) | no run has succeeded yet |
| Off-site copy | the result file of `backup-offsite` | no run recorded (job not started, or the stack runs without `docker-compose.ops.yml`). "Up to date" means restic wrote to `OFFSITE_BACKUP_REPO`, not that this path is a separate disk |
| Off-site integrity check | the monthly `restic check` | not run yet, or no check has ever succeeded. "Overdue": the last pass is more than 35 days old |

For the two backups "overdue" is more than 26 h without a success, as in the alerts. None of this
shows that a backup can be restored: that is what the drills below are for.

## Monthly restore drill (nothing live is touched)

```bash
cd /opt/securepatrol/infra && make restore-drill
```
[`scripts/restore-drill.sh`](../../infra/scripts/restore-drill.sh) reads the newest
off-site snapshot, restores its newest application and Keycloak dumps into a
throwaway PostgreSQL container (no network, removed afterwards) and prints row
counts next to the live ones. It needs the running stack and, on the Docker disk,
free space of twice the size of both databases plus 1 GiB (it stops before restoring
otherwise: the live database is on the same disk). Do not run it around the off-site
job (`OFFSITE_SCHEDULE`, 03:30): its lock on the repository can make the prune fail.

* **Pass:** exit status 0 and `restore drill passed`: both dumps are at most 36 h
  old, they restore, and the login database has users. Also look at the counts:
  restored ones are at or a little below the live ones (the difference is what
  arrived since the dump). A large gap is a failure even though the script passed.
* **Fail:** treat it like a failed backup. `docker compose logs backup-offsite
  notification-worker`, `make offsite-check`, then `make offsite-backup` and repeat.
* Record the date, the printed dump names and the result in the operations log.

It does not restore photos, `.env`, certificates or the signer key, and it does not
start the app on the restored data. The full drill does.

## Restore one database (e.g. bad data, failed migration)

```bash
cd infra
# newest dump from the backups bucket (or infra/backups/<time>-pre-…/):
docker compose run --rm --no-deps --entrypoint sh minio-init \
  -c 'mc ls sp/$MINIO_BUCKET_BACKUPS/postgres/ | tail -3'      # Keycloak: …/keycloak/
docker compose run --rm --no-deps --entrypoint sh -v "$PWD/backups:/out" minio-init \
  -c 'mc cp sp/$MINIO_BUCKET_BACKUPS/postgres/<file>.dump /out/restore.dump'
sh scripts/restore-db.sh app backups/restore.dump        # asks for confirmation
# Keycloak: sh scripts/restore-db.sh keycloak <keycloak dump>
```
`restore-db.sh` stops the services using that database (api + worker, or Keycloak),
restores it as the owning role (`--clean --single-transaction`) and starts them again.
A dump taken **before an upgrade** (Keycloak 26 → 24, or an app version with newer
migrations) goes back with `RESTORE_FRESH=1`: the schema is emptied in the same
transaction, so no table of the newer version survives — and start the matching older
image ([*Upgrading Keycloak*](keycloak.md#upgrading-keycloak-24--26-and-every-later-26x-release), [Releases](releases.md)). A Keycloak dump is always opened by the same or a
newer Keycloak (newer ones migrate it again on start), never by an older one.
Practise the restore on a spare machine at least once before go-live (drill below).

## Full restore drill (disaster recovery, ≤ 4 h)

Practise this on a spare machine before go-live and then **every quarter** (record the
date, duration and problems in the operations log). You need, from outside the server:
the off-site disk, `OFFSITE_RESTIC_PASSWORD`, and the offline copy of the **signer
key** and `signed-heads.jsonl` ([Signer service](signer.md); they are not in the off-site
copy on purpose).

1. **Server:** install Docker, `make`, `jq`, `openssl`, `git`; clone the repo and check
   out the deployed tag (`git checkout --detach refs/tags/vX.Y.Z`).
2. **Off-site disk:** mount it, e.g. at `/mnt/securepatrol-offsite`.
3. **Config bundle** (needs `OFFSITE_RESTIC_PASSWORD` from the password manager):
   ```bash
   export RESTIC_PASSWORD='…'   # typed, not saved in history: use `read -rs RESTIC_PASSWORD`
   docker run --rm -e RESTIC_PASSWORD -v /mnt/securepatrol-offsite:/repo:ro -v /tmp/sp-restore:/restore \
     restic/restic:0.19.1 -r /repo --no-lock restore latest --target /restore
   cd /opt/securepatrol/infra
   install -m 600 /tmp/sp-restore/cache/staging/config/infra.env .env
   mkdir -p nginx/certs && cp -a /tmp/sp-restore/cache/staging/config/certs/. nginx/certs/
   ```
   If the server gets a new address, change `SERVER_HOST` and get its Let's Encrypt
   certificate ([Certificates](certificates.md)).
4. **Databases:** `docker compose up -d postgres`, wait until healthy, then
   ```bash
   B=/tmp/sp-restore/cache/staging/$(grep ^MINIO_BUCKET_BACKUPS= .env | cut -d= -f2)
   ls -t $B/postgres/ | head -3            # newest app dump
   ls -t $B/keycloak/ | head -3            # newest Keycloak dump (same run)
   RESTORE_CONFIRM=securepatrol sh scripts/restore-db.sh app $B/postgres/<newest>.dump
   RESTORE_CONFIRM=keycloak sh scripts/restore-db.sh keycloak $B/keycloak/<newest>.dump
   ```
   (If no Keycloak dump exists, use the newest pre-deploy dump or re-create users from
   the realm files.)
5. **Photos and dump history:**
   ```bash
   docker compose up -d minio minio-init
   P=$(grep ^MINIO_BUCKET_PHOTOS= .env | cut -d= -f2)
   docker compose run --rm --no-deps --entrypoint sh -v /tmp/sp-restore/cache/staging:/restore:ro \
     minio-init -c 'mc mirror --overwrite /restore/$MINIO_BUCKET_PHOTOS sp/$MINIO_BUCKET_PHOTOS && mc mirror --overwrite /restore/$MINIO_BUCKET_BACKUPS sp/$MINIO_BUCKET_BACKUPS'
   ```
6. **Signer key**, before anything starts the signer: it only runs with the key the
   restored database knows, and `make up` would create a new one if the volume is empty.
   Put the offline copy on its volume (`VERSION=dev`: `docker compose build api` first):
   ```bash
   docker compose run --rm --no-deps -T --entrypoint sh signer \
     -c 'umask 277 && cat > /keys/signer.key' < /path/to/signer.key
   docker compose run --rm --no-deps -T signer pubkey      # must be the recorded fingerprint
   # signed-heads.jsonl, if you have a copy:
   docker compose run --rm --no-deps -T --entrypoint sh signer \
     -c 'umask 077 && cat > /keys/signed-heads.jsonl' < /path/to/signed-heads.jsonl
   ```
   If the key is lost, start the stack and follow *Loss or compromise* in [Signer service](signer.md) (new
   epoch; every client must pin the new fingerprint).
7. **Start.**
   * **Real disaster:** `make up` (or `infra/scripts/deploy.sh vX.Y.Z` for registry images).
   * **Rehearsal:** never `make up`. The restored copy has the real recipients and
     secrets: the worker would send queued alerts and reports to real people, and
     `backup-offsite` would write to the real repository. Leave both out
     (`VERSION=dev`: `docker compose build api web` first). `make preflight` creates the
     files in `infra/secrets/`, which the off-site copy does not hold and the API needs:
     ```bash
     make preflight
     docker compose up -d --wait postgres redis minio keycloak api web nginx signer
     sh scripts/keycloak-config.sh
     ```
8. **Check:** web login with OTP, photos of last week open, *Settings → Backups* shows
   history, `docker compose ps signer` is healthy. After a real disaster also: a tablet
   syncs, *Settings → System status* turns green after the next backup and off-site run,
   Grafana shows all targets up.
9. `shred -u` / `rm -rf /tmp/sp-restore` when done — it contains secrets. After a
   rehearsal also `docker compose down -v` on the spare machine.

**Comparing a rehearsal with production:** count rows of a few tables
(`docker compose exec postgres psql -U postgres -d securepatrol -c 'select count(*) from incidents'`).
`make offsite-check` on the production server verifies 10 % of the stored data.
