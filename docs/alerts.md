# Alert catalogue

One section per Prometheus alert in
[`infra/prometheus/alerts.yml`](../infra/prometheus/alerts.yml). Each rule's
`runbook_url` points at its section here. The heading is the alert name, so the
link is `docs/alerts.md#<alertname in lower case>`. CI
(`infra/scripts/check-alert-catalogue.py`) fails when a rule has no section, a
section has no rule, or a `runbook_url` points anywhere else.

For the background, see [Monitoring](ops/monitoring.md)
(metrics, SLOs, endpoints) and the
[operator guide](operator-guide.md#1-monitoring--is-it-green) (plain-language version).
Commands below run on the server in `/opt/securepatrol/infra`.

## How alerts reach you

* **Who is paged.** Alertmanager has one route
  ([`alertmanager.yml.tmpl`](../infra/alertmanager/alertmanager.yml.tmpl)): every
  alert is e-mailed to `ALERT_EMAIL_TO`. The subject is
  `[GARDA <server>] FIRING <alertname> (<severity>)`, plus `realm <realm>` when
  the alert has a realm. A *resolved* mail follows when the alert clears.
  * `critical`: first mail after about 10 s, then **every hour** until resolved.
  * `warning`: first mail after about 30 s, then every 12 hours.
* **No `ALERT_EMAIL_TO`** (Alertmanager runs `alertmanager-noemail.yml`): nobody is
  paged. Alerts only show in the Alertmanager UI and Grafana.
* **Muted while the cause fires:** `APIDown` mutes `PublicEndpointDown` and
  `APIAvailabilityBurnRate`; `WorkerHeartbeatMissing` mutes `WorkerHeartbeatStale`.
* **Second path.** The app sends its own ops alerts (`ops_backup_failed`,
  `ops_sos_undelivered`, ...) through its own channels; see
  [Notifications](ops/notifications.md). They work independently of this catalogue.
* **Where to look.** Grafana `:3001`, Prometheus `:9090` and Alertmanager `:9093`
  are bound to localhost on the server. Open them through an SSH tunnel:
  `ssh -L 3001:127.0.0.1:3001 -L 9090:127.0.0.1:9090 -L 9093:127.0.0.1:9093 <server>`.
  The Grafana folder *GARDA* has the dashboards named below.

## Acknowledging an alert

Alertmanager has no "acknowledge" button. An alert stops when its condition
clears. While you work on the cause, add a **silence** in the Alertmanager UI
(`http://127.0.0.1:9093`, *New silence*). Match `alertname`, and also `realm`
when the alert has one. Write who you are and why in the comment, and set an end
time. Expire the silence once the fix is in, so the next failure pages again.

The exception is `SOSUnacknowledged`: acknowledge the SOS itself in the web app
(see that section). Do not silence it.

---

## Safety and notifications

### WorkerHeartbeatStale

* **Severity:** critical (hourly e-mail).
* **Fires when:** the worker's heartbeat (`sp_worker_heartbeat_timestamp_seconds`)
  is older than 2 minutes for 1 minute.
* **Means:** the notification worker still runs but its dispatcher or scheduler
  stalled. SOS, SLA and absence notifications are **not being sent**.
* **Check first:** `docker compose ps notification-worker` (the healthcheck turns
  red after 60 s without a tick), then `make logs`. The worker claims
  notifications from Postgres, so check `PostgresDown` too. Then restart the
  worker: `docker compose restart notification-worker`. See the
  *Worker "unhealthy"* row of [Troubleshooting](ops/troubleshooting.md).
* **Acknowledge:** silence while you fix it; SOS delivery is down meanwhile, so
  tell the sites to phone.
* **Resolved when:** *Overview -> Worker heartbeat age* is back under 2 minutes
  and the worker container is `healthy`.

### WorkerHeartbeatMissing

* **Severity:** critical (hourly e-mail). Mutes `WorkerHeartbeatStale`.
* **Fires when:** Prometheus has had no `sp_worker_heartbeat_timestamp_seconds` at
  all for 5 minutes.
* **Means:** the worker is down, or Prometheus cannot scrape
  `notification-worker:9091/metrics`. Notifications are not being sent.
* **Check first:** `docker compose ps notification-worker` and
  `docker compose logs notification-worker --tail 200`. Prometheus *Status ->
  Targets* shows the scrape error for job `worker` (`TargetDown` fires for it too).
* **Acknowledge:** silence while you fix it.
* **Resolved when:** the `worker` target is up and the heartbeat age is under
  2 minutes.

### SOSUnacknowledged

* **Severity:** critical (hourly e-mail).
* **Fires when:** `sp_sos_unacknowledged` is above 0 for 5 minutes.
* **Means:** a guard pressed SOS and no supervisor has acknowledged it for more
  than 5 minutes. An acknowledgement from a tablet without a verified guard token
  does not count ([api.md, `/sos/:id/acknowledge`](api.md)). The app also sends
  its own `sos_unacknowledged` reminders to the site's rules
  ([Notifications, *SOS reminders*](ops/notifications.md)).
* **Check first:** **call the site.** The web app's SOS banner lists the open
  alerts of every site you can see. If no SOS notification arrived at all, check
  `WorkerHeartbeatStale`, `NotificationsFailing` and *Settings -> Notification log*.
* **Acknowledge:** a supervisor or admin acknowledges the SOS in the web app. That
  is what clears the alert. Do not silence it.
* **Resolved when:** *Overview -> Unacknowledged SOS* is 0.

### NotificationsFailing

* **Severity:** critical (hourly e-mail). Grouped by `event`.
* **Fires when:** a notification was marked `failed` in the last 15 minutes
  (`sp_notifications_failed_total` increased). No wait time.
* **Means:** a delivery used up all its retries (SOS retries for about
  30 minutes, other events after 30 s, 2, 10 and 30 minutes) and was given up.
  The `event` label says which kind.
* **Check first:** *Settings -> Notification log* (the error per row) and
  *Settings -> Channels -> Send test* for SMTP and WhatsApp (credentials, quota,
  template). See [Notifications](ops/notifications.md). A failed row can be
  retried from the log once.
* **Acknowledge:** silence while you fix the channel. The alert clears on its
  own 15 minutes after the last failure, **fixed or not**.
* **Resolved when:** *Send test* succeeds and new rows in the notification log
  turn `sent`.

### NotificationErrorRateHigh

* **Severity:** warning (12-hourly e-mail).
* **Fires when:** more than 20 % of notification attempts over 15 minutes end in
  `error`, `fail*` or `retry`, for 10 minutes.
* **Means:** a channel is degraded. Deliveries are retrying; if it lasts, they
  turn into `NotificationsFailing`.
* **Check first:** *Overview -> Notifications by channel / result* shows which
  channel. Then *Settings -> Channels -> Send test* for that channel, and the
  provider's status (SMTP relay, Meta WhatsApp).
* **Acknowledge:** silence while you fix it.
* **Resolved when:** the failing share is back under 20 %.

### NotificationQueueBacklog

* **Severity:** warning (12-hourly e-mail). Per `lane` (`sos` or `normal`).
* **Fires when:** more than 50 notifications are waiting in one lane for
  10 minutes (`sp_notification_queue_depth`).
* **Means:** the senders cannot keep up. Usually a slow channel (every send waits
  up to 30 s) or a stalled worker. A backlog in the `sos` lane delays SOS alerts.
* **Check first:** *Overview -> Queue depth by lane*, the worker log
  (`make logs`) and the channel's *Send test*. The number of senders is
  `NOTIFY_WORKERS` (default 4,
  [Monitoring, tuning](ops/monitoring.md)).
* **Acknowledge:** silence while you fix it.
* **Resolved when:** the lane is back under 50 and keeps falling.

## Backups and jobs

### BackupStale

* **Severity:** critical (hourly e-mail).
* **Fires when:** the last successful database backup is more than 26 hours old
  (RPO 24 h), and at least one backup has succeeded before.
* **Means:** last night's dump failed or did not run. The app also raises
  `ops_backup_failed` / `ops_backup_stale`.
* **Check first:** *Settings -> Backups* and *Settings -> System status*, then
  `make logs` for the `pg_dump` error. Usual causes are a full MinIO disk or a
  `BACKUP_TIMEOUT` too short for the database
  ([Backups](ops/backups.md),
  [Troubleshooting](ops/troubleshooting.md)). After the fix, run *Back up now*.
* **Acknowledge:** silence while you fix it.
* **Resolved when:** *System status* shows the database backup as up to date.

### BackupMetricMissing

* **Severity:** warning (12-hourly e-mail).
* **Fires when:** for 30 hours the worker has reported no successful backup:
  `sp_backup_last_success_timestamp_seconds` is missing or 0.
* **Means:** either a fresh install that never made a backup, or Prometheus
  cannot read the worker's metrics (`BackupStale` cannot fire then).
* **Check first:** *Settings -> Backups*. No successful run: press *Back up now*
  and follow `BackupStale` if it fails. Runs exist: check the `worker` target in
  Prometheus *Status -> Targets* (`TargetDown`).
* **Acknowledge:** silence while you fix it.
* **Resolved when:** the metric shows a recent backup time (*Jobs, backups,
  certificates -> DB backup age*).

### OffsiteBackupStale

* **Severity:** critical (hourly e-mail).
* **Fires when:** the off-site (restic) copy has not succeeded for more than
  26 hours (`sp_offsite_backup_last_success_timestamp_seconds`, read by
  node-exporter from the job's textfile).
* **Means:** the nightly `backup-offsite` run (`OFFSITE_SCHEDULE`, default 03:30)
  is failing or not running, so the off-site disk is falling behind.
* **Check first:** `docker compose logs backup-offsite`. Check that
  `OFFSITE_BACKUP_REPO` (second disk or NAS) is mounted, then run
  `make offsite-backup` by hand
  ([Backups](ops/backups.md),
  [operator guide §6](operator-guide.md#6-troubleshooting--the-top-10-symptoms)).
* **Acknowledge:** silence while you fix it.
* **Resolved when:** *System status* shows the off-site copy as up to date.

### OffsiteBackupFailed

* **Severity:** critical (hourly e-mail).
* **Fires when:** the last off-site run reported failure
  (`sp_offsite_backup_last_result == 0`).
* **Means:** a bucket or the config bundle could not be copied. The run still
  snapshots the rest and prunes nothing
  ([Backups](ops/backups.md)). Or the repository cannot be read: off-site disk
  not mounted, a new empty disk, or a wrong `OFFSITE_RESTIC_PASSWORD`. The
  scheduled run never creates a repository (D-168).
* **Check first:** `docker compose logs backup-offsite` names the failed part;
  fix it, then run `make offsite-backup`.
* **Acknowledge:** silence while you fix it.
* **Resolved when:** a run succeeds (the result goes back to 1).

### OffsiteCheckFailed

* **Severity:** warning (12-hourly e-mail).
* **Fires when:** the monthly `restic check` failed
  (`sp_offsite_check_last_result == 0`).
* **Means:** the off-site repository may be damaged. Copies may not restore.
* **Check first:** `make offsite-check` and `docker compose logs backup-offsite`.
  [`make restore-drill`](ops/backups.md#monthly-restore-drill-nothing-live-is-touched)
  shows whether the newest snapshot still restores. If the disk itself is dead,
  swap to the spare disk and run `make offsite-backup`
  ([operator guide §6](operator-guide.md#6-troubleshooting--the-top-10-symptoms)).
* **Acknowledge:** silence while you fix it.
* **Resolved when:** `make offsite-check` passes.

### OffsiteMetricMissing

* **Severity:** warning after 1 hour, critical (hourly e-mail) after 2 hours.
* **Fires when:** there is no `sp_offsite_backup_last_success_timestamp_seconds`
  series at all. The other off-site alerts then see nothing to compare.
* **Means:** the off-site job has never written its textfile: `backup-offsite` is
  not running, no run has happened since install, or node-exporter cannot read
  the `offsite-status` volume.
* **Check first:** `docker compose ps backup-offsite` and
  `docker compose logs backup-offsite`, then run `make offsite-backup` by hand
  ([Backups](ops/backups.md)). On a fresh install this fires until the first
  copy, which the install summary asks for.
* **Acknowledge:** silence while you fix it.
* **Resolved when:** a run has written the metrics (success or failure).

### JobNotSucceeding

* **Severity:** warning (12-hourly e-mail). Per job (`exported_job` label).
* **Fires when:** a scheduled worker job has errors in the last 30 minutes and no
  success in that time. It also fires for a job that has not succeeded since the
  worker started.
* **Means:** one background job (retention, chain_verify, ...) keeps failing.
  The app's in-app counterpart is `ops_job_failing` (5 failures in a row).
* **Check first:** `make logs` and look for the job's error. *Jobs, backups,
  certificates -> Scheduler jobs* and *Time since last success*. For
  `chain_verify` see also `ChainVerifyStale`; for backups, `BackupStale`.
* **Acknowledge:** silence by `alertname` and `exported_job` while you fix it.
* **Resolved when:** the job records a success.

## API and public endpoints

### TargetDown

* **Severity:** warning (12-hourly e-mail).
* **Fires when:** Prometheus cannot scrape a target (`up == 0`) for 3 minutes.
  The `job` label is one of `prometheus`, `alertmanager`, `api`, `worker`,
  `keycloak`, `minio`, `node`, `cadvisor`, `postgres`, `redis`, `blackbox`,
  `probe_https`, `probe_photos`.
* **Means:** that service or its exporter is down or unreachable. If
  `postgres-exporter` or `redis-exporter` is down, `PostgresDown` / `RedisDown`
  cannot fire, so this alert is the only signal. For `api` and `worker` the
  critical `APIDown` / `WorkerHeartbeatMissing` fire as well.
* **Check first:** Prometheus *Status -> Targets* shows the error;
  `docker compose ps` and `docker compose logs <service> --tail 200`.
  *Host & containers -> Scrape targets up*.
* **Acknowledge:** silence by `alertname` and `job` while you fix it.
* **Resolved when:** the target is up again.

### APIDown

* **Severity:** critical (hourly e-mail). Mutes `PublicEndpointDown` and
  `APIAvailabilityBurnRate`.
* **Fires when:** the `api` target cannot be scraped for 2 minutes.
* **Means:** the API is down. The web app does not work and tablets cannot sync
  (they keep their records queued offline).
* **Check first:** `docker compose ps api` and
  `docker compose logs api --tail 200`. The API needs Postgres and Redis, so check
  `PostgresDown` / `RedisDown`. Right after a deploy, see
  [*Release / rollback*](ops/releases.md#release--rollback).
* **Acknowledge:** silence while you fix it.
* **Resolved when:** the `api` target is up and `https://<server>/health` answers 200.

### APILatencyHigh

* **Severity:** warning (12-hourly e-mail).
* **Fires when:** the API's p95 request time is above 2 s for 15 minutes.
* **Means:** users and tablets see slow responses.
* **Check first:** *Overview -> Latency p50 / p95 / p99* and *Slowest routes
  (p95)*. Check host CPU and memory (*Host & containers*) and
  `PostgresConnectionsHigh`. See
  [operator guide §6, *Slow page load*](operator-guide.md#6-troubleshooting--the-top-10-symptoms).
* **Acknowledge:** silence while you fix it.
* **Resolved when:** p95 is back under 2 s.

### PublicEndpointDown

* **Severity:** critical (hourly e-mail). Muted by `APIDown`.
* **Fires when:** a blackbox probe fails (`probe_success == 0`) for 3 minutes.
  Probed: `https://<server>/health` and `https://<server>/` (expect 2xx), and
  the photos endpoint `https://<server>:9443/` (expects 403).
* **Means:** browsers and tablets cannot reach the server over HTTPS at that
  address: nginx, TLS, or (for `:9443`) MinIO is failing.
* **Check first:** *Jobs, backups, certificates -> Probe success* shows which
  instance. `docker compose ps nginx`, then the certificate
  ([Certificates](ops/certificates.md)). For `:9443`, see the
  *Photos don't load* row of [Troubleshooting](ops/troubleshooting.md).
  `/health` also fails when the database or Redis is down.
* **Acknowledge:** silence by `alertname` and `instance` while you fix it.
* **Resolved when:** every probe succeeds again.

### CertificateExpiresSoon

* **Severity:** warning (12-hourly e-mail).
* **Fires when:** a probed certificate expires in less than 21 days.
* **Means:** renewal is due. Tablets reject expired certificates.
* **Check first:** `sudo systemctl status garda-certs-renew.timer`. When the
  timer is healthy it renews inside this window; `make certs-renew` forces it.
  See [*Rotate the leaf*](ops/certificates.md#rotate-the-leaf-automatic-and-manual)
  and, for a Let's Encrypt certificate,
  [*Public certificate*](ops/certificates.md#public-certificate-lets-encrypt--production-tls).
* **Acknowledge:** silence until the timer's next run if it is healthy.
* **Resolved when:** the probe reports more than 21 days left.

### CertificateExpiresVerySoon

* **Severity:** critical (hourly e-mail).
* **Fires when:** a probed certificate expires in less than 7 days.
* **Means:** automatic renewal has failed for two weeks. Once the certificate
  expires, tablets stop syncing.
* **Check first:** renew now: `make certs-renew` (or the Let's Encrypt steps), then
  find out why the timer failed (`sudo systemctl status garda-certs-renew.timer`).
  If nginx fails after renewal, `make certs-restore-previous`; full lock-out:
  [*Recover a locked-out box*](ops/certificates.md#recover-a-locked-out-box).
* **Acknowledge:** do not leave it silenced; renew.
* **Resolved when:** the probe reports more than 7 days left (and
  `CertificateExpiresSoon` clears at 21).

## Host, containers and data stores

### DiskAlmostFull

* **Severity:** warning (12-hourly e-mail). Per `mountpoint`.
* **Fires when:** a real filesystem is more than 85 % full for 10 minutes.
* **Means:** a full disk stops PostgreSQL. You have time, but not much.
* **Check first:** `df -h` and *Host & containers -> Filesystem usage*. Most of
  the growth is under Docker (database, photos, dumps). Backups are kept 35 days,
  pre-deploy dumps in `infra/backups/` the newest 10
  ([Backups](ops/backups.md)). Container
  logs are capped ([Monitoring, *Logs*](ops/monitoring.md)).
  Free space or grow the disk.
* **Acknowledge:** silence while you free space.
* **Resolved when:** usage is below 85 %.

### DiskCriticallyFull

* **Severity:** critical (hourly e-mail). Per `mountpoint`.
* **Fires when:** a real filesystem is more than 95 % full for 5 minutes.
* **Means:** PostgreSQL is about to stop writing (SOS, attendance, scans).
* **Check first:** as `DiskAlmostFull`, now. Do not delete files under
  `/var/lib/docker` by hand.
* **Acknowledge:** silence only once space is being freed.
* **Resolved when:** usage is below 95 % (and then 85 %).

### ContainerRestarting

* **Severity:** warning (12-hourly e-mail).
* **Fires when:** a Compose container started more than twice in 15 minutes.
* **Means:** it crashes in a loop (bad config, a missing dependency, out of memory).
* **Check first:** `docker compose ps` and
  `docker compose logs <service> --tail 200`. *Host & containers -> Container
  (re)starts*. If memory is the cause, see `ContainerMemoryNearLimit`.
* **Acknowledge:** silence by `alertname` and service while you fix it.
* **Resolved when:** no more restarts for 15 minutes.

### ContainerMemoryNearLimit

* **Severity:** warning (12-hourly e-mail).
* **Fires when:** a container uses more than 90 % of its memory limit for
  10 minutes. Only Keycloak, MinIO, Prometheus and Grafana have limits.
* **Means:** the container is close to being killed for memory.
* **Check first:** *Host & containers -> Memory by service*. Raise the matching
  `*_MEM_LIMIT` in `.env` and recreate the service with `docker compose up -d`
  ([Component notes](ops/components.md)).
* **Acknowledge:** silence while you fix it.
* **Resolved when:** usage stays below 90 % of the limit.

### PostgresDown

* **Severity:** critical (hourly e-mail).
* **Fires when:** postgres-exporter cannot reach PostgreSQL (`pg_up == 0`) for
  2 minutes.
* **Means:** nothing works. The API fails its health check, and the worker cannot
  claim notifications, so SOS alerts are not sent.
* **Check first:** `docker compose ps postgres` and
  `docker compose logs postgres --tail 200`. Check `DiskCriticallyFull`. For bad
  data or a failed migration, see
  [*Restore one database*](ops/backups.md#restore-one-database-eg-bad-data-failed-migration).
* **Acknowledge:** silence while you fix it.
* **Resolved when:** `pg_up` is 1 and `APIDown` / `WorkerHeartbeat*` have cleared.

### PostgresConnectionsHigh

* **Severity:** warning (12-hourly e-mail).
* **Fires when:** open connections are above 80 % of `max_connections` for
  10 minutes.
* **Means:** new connections will soon be refused. The API and worker each open
  up to `DB_MAX_CONNS` (default 20 per process); Keycloak and the signer add their own.
* **Check first:** *Host & containers -> PostgreSQL connections*, and whether
  `DB_MAX_CONNS` was raised in `.env`
  ([Monitoring, tuning](ops/monitoring.md)). Look at
  `APILatencyHigh`: slow queries hold connections.
* **Acknowledge:** silence while you fix it.
* **Resolved when:** connections are below 80 %.

### RedisDown

* **Severity:** critical (hourly e-mail).
* **Fires when:** redis-exporter cannot reach Redis (`redis_up == 0`) for
  2 minutes.
* **Means:** Redis only wakes the notification senders up faster. Notifications
  still go out within about 2 s ([Notifications](ops/notifications.md)), but
  the API's `/health` reports unhealthy, so the `/health` probe
  (`PublicEndpointDown`) fails too.
* **Check first:** `docker compose ps redis` and
  `docker compose logs redis --tail 200`.
* **Acknowledge:** silence while you fix it.
* **Resolved when:** `redis_up` is 1.

### HostMemoryLow

* **Severity:** warning (12-hourly e-mail).
* **Fires when:** less than 10 % of the server's memory is available for
  10 minutes.
* **Means:** the kernel may start killing processes.
* **Check first:** *Host & containers -> Memory available* and *Memory by
  service*, or `docker stats` on the server.
* **Acknowledge:** silence while you fix it.
* **Resolved when:** more than 10 % is available.

## SLO burn rates

SLOs: API 99.5 % of requests without 5xx over 30 days; SOS 99 % of deliveries
within 60 s over 30 days. Each alert exists twice: **critical** when the budget
burns 14.4x too fast over 1 h and 5 m, **warning** at 6x over 6 h and 30 m
([Monitoring](ops/monitoring.md)). The rules are tested in
[`alerts_test.yml`](../infra/prometheus/alerts_test.yml).

### APIAvailabilityBurnRate

* **Severity:** critical (5xx share above 7.2 %, for 2 minutes) or warning
  (above 3 %, for 15 minutes). Muted by `APIDown`.
* **Means:** the API answers too many requests with 5xx (the API does not
  record `/health`, `/ready` or `/metrics`). At this rate the 30-day error
  budget is gone in about 2 days (critical) or 5 days (warning).
* **Check first:** *Overview -> 5xx ratio* and *SLO error budget*. Every 5xx is
  logged with its `request_id`: `docker compose logs api --tail 200`. A recent
  deploy is the usual suspect
  ([*Release / rollback*](ops/releases.md#release--rollback)).
* **Acknowledge:** silence by `alertname` while you fix it.
* **Resolved when:** the 5xx share falls below the threshold in both windows.

### SOSDeliveryBurnRate

* **Severity:** critical (more than 14.4 % of SOS deliveries slower than 60 s,
  for 2 minutes) or warning (more than 6 %, for 15 minutes).
* **Means:** SOS notifications reach recipients late. The time is measured from
  the SOS being raised to the delivery being sent (`sp_sos_delivery_seconds`).
* **Check first:** `WorkerHeartbeatStale`, `NotificationQueueBacklog` (lane `sos`),
  *Overview -> Notifications by channel / result*, and the SMTP / WhatsApp
  provider.
* **Acknowledge:** silence while you fix it.
* **Resolved when:** the slow share falls below the threshold in both windows.

## Record chain integrity

See [*Signer service*](ops/signer.md)
and [chain-verification.md](chain-verification.md). Metrics carry the realm only;
which site and record is never in metrics or logs.

### ChainBreakDetected

* **Severity:** critical (hourly e-mail). Per `realm`. No wait time.
* **Fires when:** the hourly `chain_verify` job found a proven break in a site of
  the realm (`sp_chain_break_detected == 1`).
* **Means:** a record or chain entry was changed, deleted or reordered, or a head
  the signer recorded is missing from the database. **Treat it as a security
  incident:** do not change or restore data before you know who did what.
* **Check first:** find the site. Run the
  [online check](chain-verification.md#online-check-no-tool-needed) for each site
  of the realm (`summary.state` `broken` names the first break), or
  `docker compose exec signer /app/signer verify --site <uuid> --pin <fingerprint>`
  ([*Signer service*](ops/signer.md), *Check*). Also read `docker compose logs signer` and
  the *Integrity* dashboard. Note the time in the incident log.
* **Acknowledge:** a real break does not heal. The alert stays until a run finds
  every site of the realm intact. Silence it by `alertname` and `realm`, with the
  incident reference in the comment, until the incident is closed.
* **Resolved when:** an hourly run finds every site of the realm intact
  (*Integrity -> Chain verify health per realm*).

### ChainVerifyStale

* **Severity:** warning (12-hourly e-mail). Per `realm`.
* **Fires when:** no run has verified every site of the realm for more than
  3 hours, for 15 minutes (`sp_chain_last_verified_timestamp_seconds`).
* **Means:** the hourly `chain_verify` job is not running, or it cannot prove a
  site. If the worker cannot reach the signer (`SIGNER_URL`), every site without
  a proven break reads `error` (D-148). A site with entries but no signed head yet
  (new site, signer not running) is unproven.
* **Check first:** `docker compose ps signer` (healthy?) and
  `docker compose logs signer`. Check `JobNotSucceeding` for `chain_verify`, and
  the *Integrity* dashboard.
* **Acknowledge:** silence by `alertname` and `realm` while you fix it.
* **Resolved when:** the next hourly run verifies every site of the realm.
