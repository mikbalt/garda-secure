# Releases, deploys and rollback (INF-C1/C2/C5, INF-M4)

Flow: merge to `init` → CI green (backend, web, infra, **e2e stack**) → tag
`vX.Y.Z` → workflow *CD — Release & Deploy* verifies the tag is on `init` and that all
required CI runs succeeded for that commit → builds and pushes
`ghcr.io/<owner>/securepatrol/{api,web,backup-offsite}:vX.Y.Z` (SBOM + provenance,
Trivy) → waits for approval in the **production** environment → SSH to the server →
`infra/scripts/deploy.sh vX.Y.Z`.

`deploy.sh` refuses a dirty work tree, preflights, pulls the images by tag and checks
their digests, **dumps both databases** (`infra/backups/<time>-pre-vX.Y.Z-from-vA.B.C/`),
runs `docker compose up -d --wait`, `keycloak-config`, writes `VERSION`/`IMAGE_REPO`
into `.env`, and keeps the images of the 3 newest versions (never the previous one).
Images are never built on the server. The API applies pending DB migrations on start
(as `APP_DB_USER`, [First install](install.md#database-roles-inf-s4)); the worker starts only once the API is healthy.

Without the registry (`VERSION=dev`, e.g. a test server): `git pull && make up`
rebuilds the images locally — take `make backup-db` first.

## One-time GitHub setup

* **Settings → Environments → production:** *Required reviewers* = you (or a second
  person); *Deployment branches and tags* → *Selected* → tag rule `v*`.
* **Settings → Rules → Rulesets:** a tag ruleset for `v*` (restrict creation/update/
  deletion to maintainers, block force-push) and a branch ruleset for `init` (PR + CI
  checks required, code-owner review, no force-push).
* **Environment secrets (production):**

| Secret | Required | Meaning |
|---|---|---|
| `DEPLOY_HOST`, `DEPLOY_USER`, `DEPLOY_KEY` | yes | SSH target and private key (deploy user in the `docker` group) |
| `DEPLOY_HOST_FINGERPRINT` | yes | SSH host key fingerprint: `ssh-keyscan -t ed25519 <host> \| ssh-keygen -lf - \| awk '{print $2}'` (`SHA256:…`) |
| `DEPLOY_PORT` | no | SSH port (default 22) |
| `DEPLOY_PATH` | no | repo path on the server (default `/opt/securepatrol`) |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD`, `SMTP_FROM`, `DEPLOY_NOTIFY_EMAIL` | no | deploy result e-mail; skipped when unset |

Registry access needs nothing extra: the job passes its short-lived `GITHUB_TOKEN`
(`packages: read`) to the server for the pull and logs out afterwards.

* **Repository secrets for the Android release** (ci-mobile, optional):
  `ANDROID_KEYSTORE_BASE64` (`base64 -w0 upload-keystore.jks`), `ANDROID_KEYSTORE_PASSWORD`,
  `ANDROID_KEY_ALIAS`, `ANDROID_KEY_PASSWORD`. Without them the release job is skipped
  with a notice; a debug-signed APK is never published.

## Server preparation

Clone to `/opt/securepatrol` with a read-only deploy key (the deploy user must be able
to run `docker` and `git fetch`), create `infra/.env` (`make env`), set
`IMAGE_REPO=ghcr.io/<owner>/securepatrol` in it, get the Let's Encrypt certificate
([Certificates](certificates.md)), mount the off-site disk.
Do not edit tracked files on the server — the deploy refuses a dirty work tree;
machine-specific settings belong in `.env`.

## Release / rollback

* Release: `git tag v1.2.3 && git push origin v1.2.3` (or *Run workflow* with an
  existing tag).
* **Before tagging:** run the [pre-release live-alert smoke](notifications.md#pre-release-live-alert-smoke)
  (`scripts/smoke-alerts.sh`; CI does not live-send).
* **Before every image rollback, and before emptying `VENDOR_REALM`:** step 0 below, while
  the new code still runs.
* **Rollback without schema change** (both releases have the same migrations): step 0, then
  run the workflow with the previous tag (`cat infra/.deploy/previous` on the server) — its
  images are still on the server.
* **Turning off only `VENDOR_REALM`:** step 0, empty it in `.env`, `docker compose up -d`.
* **Rollback across a migration: do not restore the pre-deploy dump.** It drops every record
  written since the deploy, and the signer then refuses to sign (`SIGNED HEADS LOST FROM THE
  DATABASE`, D-071). Undo the schema instead:
  1. Step 0.
  2. `docker compose stop api notification-worker`
  3. **Before** checking out the old tag (it does not contain them), copy the newer releases'
     down scripts out: `cp ../backend/migrations/01[789]_*.down.sql ../backend/migrations/02[01]_*.down.sql /tmp/` (those the old release lacks). Read each one first:
     if it drops records you must keep (not just structure), do not run it — fix forward
     with a new release instead.
  4. Run them as the owner role, newest first, and set the version to the last migration the
     old release has (golang-migrate otherwise stops the old image with `no migration found
     for version 17`). 018 only drops the scorecard targets (to undo just 018, run its down
     script and set version 17). For 018 and 017, `<APP_DB_USER>` and `<POSTGRES_DB>` from `.env`:
     ```bash
     { cat /tmp/018_*.down.sql /tmp/017_*.down.sql; echo 'UPDATE schema_migrations SET version = 16, dirty = false;'; } |
       docker compose exec -T postgres psql -U <APP_DB_USER> -d <POSTGRES_DB> -v ON_ERROR_STOP=1 --single-transaction
     ```
     Only the grouping of sites under client companies and the scorecard targets are lost.
  5. Deploy the old tag.

  The dump restore ([Backups](backups.md)) stays what it is for: lost or damaged data, with the loss accepted.

**Upgrading to migration 019 (shifts never overlap).** Take a backup first (`deploy.sh` does;
`make up` does not).

* It removes the future shifts without attendance, and switches off the templates, that guards moved
  earlier still had at their old location. Each is kept in `roster_cleanup`:
  ```sql
  SELECT id, kind, data->>'guard_id' AS guard, data->>'site_id' AS site, data->>'start_time' AS start FROM roster_cleanup;
  ```
  Moved by mistake, or about to move back? Move the guard back first, then put them back
  (add `AND data->>'guard_id' = '<guard>'`):
  ```sql
  INSERT INTO shifts SELECT (jsonb_populate_record(NULL::shifts, data)).* FROM roster_cleanup WHERE kind = 'shift';
  UPDATE shift_templates SET active = true WHERE id IN (SELECT (data->>'id')::uuid FROM roster_cleanup WHERE kind = 'template');
  ```
* **Overlapping shifts** that already exist stay until someone edits them:
  ```sql
  SELECT a.guard_id, a.id, a.site_id, a.start_time, b.id AS other, b.site_id AS other_site, b.start_time AS other_start
  FROM shifts a JOIN shifts b ON b.guard_id = a.guard_id AND b.id > a.id
    AND b.start_time < a.end_time AND a.start_time < b.end_time
  WHERE a.end_time > now();
  ```
* **Overlapping templates** (also two at one location, such as a handover hour or a double entry)
  stop getting shifts on the days they collide: the template created first wins. Check every guard
  with more than one, then look at *Schedules > patterns* (a warning lists the skipped days) or at
  `template days without a shift` in the API worker log:
  ```sql
  SELECT t.guard_id, t.site_id, t.id, t.start_time, t.end_time, t.weekdays, t.valid_from, t.valid_until
  FROM shift_templates t WHERE t.active AND t.guard_id IN
    (SELECT guard_id FROM shift_templates WHERE active GROUP BY guard_id HAVING count(*) > 1)
  ORDER BY t.guard_id, t.created_at;
  ```
* Rolling back: with 020 applied, run **020 down first**, then 019 (newest first, as above); never
  set version 18 while `guard_sites` exists. Down script 019 drops only the rule; `roster_cleanup`
  stays.

**Rolling back across 020 (guards on several sites).** Older releases refuse a placed guard at the
extra site's tablet and then flag their shifts there absent. Before the rollback, remove the
placements in the web (that also removes those future shifts). Down script 020 drops only the
placements; note them first if you will roll forward again: `SELECT * FROM guard_sites WHERE ended_at IS NULL;`

**Rolling back across 021 (deactivation times).** Older releases refuse every SOS of a deactivated
guard. Down script 021 drops only the deactivation times; run it before 020 down.

**Deactivating a guard who is on shift.** One status covers all locations, so check the schedule of
the other locations too, if you can see them.

* SOS still goes out for shifts that start no later than **24 hours after the deactivation**
  (running, back-to-back, split, later the same day at any location), and while the guard is clocked
  in (24 hours at most after the clock-in). During such a shift their name stays on that tablet's
  lock screen without a PIN, so anyone at the tablet can raise an SOS in their name; it is flagged
  unverified. For a guard who must not return, also delete those shifts.
* **Once the guard has left the post, an admin of that location must close the open attendance**
  (web, *Correct attendance*, with the clock-out time). Never before: closing it can take away the
  SOS of someone still there. An online tablet signs the guard out within about a minute and gives
  no way back in; only a clock-out made before that, or while offline, still arrives.
* Not covered:
  * Shifts starting more than 24 hours after the deactivation: no name on the lock screen, SOS
    refused. Reactivate the guard if they will still work them.
  * A tablet offline since before a shift's clock window opened (and synced after the deactivation)
    has no name to press. A tablet offline since before the deactivation still lets the guard sign
    in, but its SOS is accepted only under the rules above when it arrives.
  * A clock-in still waiting on the tablet at the deactivation is refused. SOS then works only until
    the shift's end plus the clock window; an overstay is not covered.
  * Removing the guard from a location, or moving or deleting a shift, removes what it covered.
* Templates generate no shifts while the guard is inactive (they resume within an hour of
  reactivation). Editing or deleting their template keeps the shifts inside the 24 hours as one-off
  shifts and removes the later ones. Give the post to someone else.

**Step 0 — who would see more on older code.** Older releases ignore `client_org`, and a
user without a `sites` attribute sees the whole realm. From `infra/`, with the new code
still running (needs jq on the host):

```bash
sh scripts/client-rollback-check.sh                              # target predates client logins
sh scripts/client-rollback-check.sh --target-has-client-logins   # target already has them
```

It changes nothing and exits 1 while there is an account to disable:

* (a) `client-readonly` users of the vendor realm **without** `sites`;
* (b) users with `client_org` whose `sites` is missing, or holds a site ID that is not that
  client's (`by-client` is safe: old code reads it as "no site");
* (c) every user with `client_org`, because a release before client logins does not limit
  what they see (left out with `--target-has-client-logins`);
* (d) every enabled account in the realm of an inactive client. Disable the ones the client
  holds; keep your own vendor admin and the revoked-tablet accounts as they are.

Disable them in the web *Users* page (it also logs them out and removes their push
subscriptions). A vendor admin reaches only the vendor realm there; for a dedicated realm
use that realm's admin or the Keycloak console. If you disable in the console, also remove
their push snapshot, or pushes go on until it ages out (30 days):
`DELETE FROM push_users WHERE keycloak_realm = '<realm>' AND username = '<user>';`
Run it again until it says `no account to disable`.

* Never run `docker image prune -a` on the server: it would delete the rollback images.
