# Operator and maintenance guide

For the person who runs the GARDA server day to day. Non-dev. Written so it works
at 11 PM when something is broken.

The deep technical detail lives in the [operations runbook](runbook.md) — this
guide points you to the right page and says, in plain words, what you are looking
for. Indonesian version: [operator-guide.id.md](operator-guide.id.md).

## 1. Monitoring — "is it green?"

**Where to look first:** sign in to the web app and open *Settings → System
status*. That page tells you:

- Which version is running, and whether a newer release has been published.
- Whether the daily backup ran and when.
- Whether the off-site copy ran and when.
- Whether the monthly off-site integrity check passed.

You need the `platform-admin` role to see it ([runbook §2](runbook.md#2-keycloak-users-roles-mfa)).

**Deeper view (Grafana).** On the server itself, Grafana is at
`http://127.0.0.1:3001`. It is bound to localhost, so from your laptop open an
SSH tunnel first:

```sh
ssh -L 3001:127.0.0.1:3001 <your-server>
```

Then open `http://127.0.0.1:3001` in your browser. Folder *GARDA* has three
dashboards:

- **Overview** — SOS, notifications, API traffic.
- **Jobs, backups, certificates** — did last night's jobs pass?
- **Host & containers** — CPU, memory, disk.

Rule of thumb: panels are green, "last success" times are recent, no red alert
banner at the top. If any of those is wrong, see §6 below.

**E-mail alerts.** If the installer set `ALERT_EMAIL_TO`, Alertmanager also
e-mails you when something breaks. Critical alerts repeat every hour until the
problem is fixed. What each alert means and what to check first:
[alert catalogue](alerts.md). Metric names: [runbook §8](runbook.md#8-monitoring-inf-m1m2-be-o1).

## 2. Backups — what runs, where it lives

**Automatic daily dump.** Every day at `BACKUP_HOUR` in `BACKUP_TZ`
(defaults: 02:00 Asia/Jakarta) the worker dumps both databases (the app data
and the Keycloak login database) into the MinIO bucket `MINIO_BUCKET_BACKUPS`.
Kept **35 days** by default (`BACKUP_RETENTION_DAYS`).

**Automatic off-site copy.** Every night at `OFFSITE_SCHEDULE` (default 03:30)
the `backup-offsite` container copies the backups bucket **and** the photos
bucket **and** a config bundle (`.env`, TLS certs, Keycloak realm files) to the
off-site disk (`OFFSITE_BACKUP_REPO`), encrypted with `OFFSITE_RESTIC_PASSWORD`.
Kept **30 daily + 12 monthly**.

**Manual button.** *Settings → Backups → Back up now* triggers a dump on demand
(role `platform-admin`).

**Expected size.** Rough guide: the daily dump grows roughly with the number of
guards, attendance records and incidents — a few hundred MB for a small vendor.
The photos bucket is usually the biggest number; it keeps growing until the
retention jobs delete old evidence (see
[runbook §10 *Data retention*](runbook.md#10-security-settings-audit-log-and-limits-be-s)).

**What to watch.** *Settings → System status* says "Up to date" when both the
daily dump and the off-site copy ran in the last 26 hours. If either shows
"Overdue" or red, the Grafana *Jobs, backups, certificates* dashboard tells you
which job failed; then follow §6 below.

Full detail — exact table layout, encryption at rest, LUKS, restic internals:
[runbook §5](runbook.md#5-backups-and-restore-nfr-07-inf-b1b6).

## 3. Restore drill — practise once a month

A backup you have never tested is not a backup. Run the automatic drill once a
month. **It does not touch the live data.**

On the server, from the `infra/` folder:

```sh
make restore-drill
```

This picks the newest off-site snapshot, restores both databases into a
throwaway Postgres container (no network, deleted right after) and prints row
counts next to the live counts.

- **Pass** — it prints `restore drill passed` and exits 0. Both databases
  restored; row counts are close to live. Done.
- **Fail** — treat it like a failed backup. Read `docker compose logs
  backup-offsite notification-worker`, then `make offsite-check`, then
  `make offsite-backup`, and run the drill again.

Write the date, the dump file names and the result in your operations log.

**Full disaster recovery drill.** Different and heavier: install on a spare
machine from scratch, restore everything, start the stack, log in. Do it
**once per quarter** and before go-live. Step by step:
[runbook §5 *Full restore drill*](runbook.md#full-restore-drill-disaster-recovery--4-h).
Target: service back within 4 hours; at most one day of data lost.

## 4. Upgrades — safe vs maintenance window

GARDA's dependency updates (small, monthly) arrive as **Dependabot pull
requests** on GitHub. Rules of thumb and the full process:
[docs/maintenance.md](maintenance.md).

| What you see | What it is | Action |
|---|---|---|
| Dependabot PR titled "Bump the … group", all checks green | Safe minor/patch bump | Click **Merge pull request → Confirm**. |
| Dependabot PR with a red check | Build or test broke | Don't merge. Comment `@dependabot close`, or ask a developer to fix it. |
| Keycloak update, Postgres major, Node/React/Flutter major | Needs a maintenance window | Follow the planned-upgrade list in [docs/maintenance.md](maintenance.md). Never a Monday morning. |

**Deploying a release to the server.** Today the actual deploy runs on the
server from the command line:

```sh
cd /opt/securepatrol/infra
scripts/deploy.sh vX.Y.Z   # or the full commit id
```

The script backs up both databases first and prints the rollback commands if
something goes wrong. Full steps, including rollback:
[runbook §7](runbook.md#7-releases-deploys-and-rollback-inf-c1c2c5-inf-m4).

An in-app *Apply update* button (TAQ-37 Part 2) is being built and will appear
in *Settings → System status* when it ships. Until then, *System status* is
read-only — it tells you the running version and the newest release, you still
run `deploy.sh` on the server.

**When to run.** During business hours (WIB), with a second person available on
chat. Never during an active shift change. Never if `Settings → System status`
shows a red backup — fix the backup first, then upgrade.

## 5. Support contacts — who to call when

You run the server yourself. GARDA support covers **product bugs only**.

See [SUPPORT.md](../SUPPORT.md) for the full policy. Operator-friendly summary:

- **Response window:** business hours, **WIB (UTC+07:00), Monday to Friday,
  09:00 – 18:00.** Open issues outside those hours too; they are picked up the
  next business day.
- **In scope:** bugs in the GARDA backend, web dashboard or tablet app.
- **Not in scope:** the server itself, Docker, the network, backups, restores,
  upgrades, certificate renewal, Keycloak admin changes. You own those — this
  guide and the runbook are how.
- **The GARDA team does not SSH into your server.** Root credentials, backup
  keys and signer keys stay with you.
- **How to open a bug:** GitHub Issue on
  [mikbalt/garda-secure](https://github.com/mikbalt/garda-secure/issues/new),
  with the version (bottom of *Settings → System status*), repro steps, and
  the backend/web logs around the failure.
- **Security issues:** open a private security advisory on the same repo.

## 6. Troubleshooting — the top 10 symptoms

Each row: what you see → first thing to check → when to call for help.

| Symptom | First thing to check | When to escalate |
|---|---|---|
| **Stack won't start after reboot** | `cd /opt/securepatrol/infra && docker compose ps` — any container with `Exit` or `Restarting`? Then `make preflight`; it prints every failing requirement. | If preflight is green but something still won't come up: open a GitHub Issue with `docker compose logs <service>`. |
| **Browser warns about the certificate** | The server's CA is not installed on this device. Follow [docs/tls-ca.md](tls-ca.md) for Windows / macOS / Firefox. On tablets the CA is baked into the APK — reinstall the APK. | If every device trusts the CA and the warning is still there, the server leaf has probably expired: [runbook §6 *Rotate the leaf*](runbook.md#rotate-the-leaf-automatic-and-manual). |
| **Can't sign in / "invalid redirect uri"** | On the server, `cd /opt/securepatrol/infra && make keycloak-config`. It re-applies the Keycloak settings and usually fixes it. | If the command fails, see [runbook §11 *Troubleshooting*](runbook.md#11-troubleshooting). |
| **Tablet QR scan fails: `qr_invalid`, `qr_unsigned`, `qr_stale`** | The checkpoint sticker is old, copied, or printed before the last *Regenerate QR codes*. Reprint the route's QR sheet from the web app. | Never — the fix is a reprint. |
| **Daily backup missed (`ops_backup_failed` or red "Overdue" on System status)** | `cd /opt/securepatrol/infra && make logs` — look at the notification-worker lines for the `pg_dump` error. Usually: MinIO disk full, or `BACKUP_TIMEOUT` too short. Free space, retry from *Settings → Backups → Back up now*. | If two consecutive nights miss, open a GitHub Issue. |
| **Off-site backup alert** | `docker compose logs backup-offsite` — is the disk mounted? Is `OFFSITE_BACKUP_REPO` reachable? Try `make offsite-backup` manually. | If the off-site disk itself is dead, swap to the spare disk and run `make offsite-backup`. |
| **Slow page load / 429 "rate limited"** | On the server, Grafana *Overview* → API request rate. One client misbehaving, or `RATE_LIMIT_*` too low for real traffic ([runbook §10](runbook.md#10-security-settings-audit-log-and-limits-be-s)). | If every page is slow: `docker stats` for memory pressure, `df -h` for full disk. Then GitHub Issue. |
| **No notifications arriving (e-mail / WhatsApp)** | *Settings → Notification log* — any rows with errors? Rules exist for the right site? Is worker `/health` (`:9091`) green on Grafana? | If the worker is healthy and the log shows "sent" but mail never arrives, the SMTP or WhatsApp provider is rejecting — check the provider dashboard. |
| **"Device pending" on a new tablet** | *Settings → Devices* → approve the device. | Never. |
| **Certificate about to expire (`CertificateExpiresSoon` alert, 21 days out)** | Rotation is automated by the systemd timer `garda-certs-renew.timer`. Check it: `sudo systemctl status garda-certs-renew.timer`. If the timer is active and healthy, nothing to do — it renews inside the 21-day window. Manual push if needed: `make certs-renew`. | If `nginx -t` fails after renewal, roll back: `make certs-restore-previous`. Full lock-out recovery: [runbook §6 *Recover a locked-out box*](runbook.md#recover-a-locked-out-box). |

Longer symptom list — Keycloak, photos, tenancy, tablet errors:
[runbook §11](runbook.md#11-troubleshooting).

---

**When nothing in this guide covers what you see:** take a screenshot of the
error, pull `docker compose logs <service> --tail 200` for whichever service
looks wrong, and open a GitHub Issue (SUPPORT.md above).
