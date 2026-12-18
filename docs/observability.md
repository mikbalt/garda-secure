# Observability design (audit + gaps)

Status: **proposed**. Written against `init` at `7c4f761`. Nothing here is built yet.
Scope: what GARDA already measures, logs and alerts on, what is missing, and the smallest set of
changes that closes the gaps. Citations are `path:line` on that commit.

Words: **box** = one install (one Docker Compose server, one vendor). **Realm** = one Keycloak realm =
one client company of that vendor (`sites.keycloak_realm`). **Operator** = whoever runs the box.

Rule for this document: extend Prometheus, Alertmanager and Grafana, which are already in compose.
A new service has to beat "extend what exists"; none does in v1 (see §1.3 and §6.3).

---

## 0. Audit summary

| Area | What exists (cited below) | Main gap |
|---|---|---|
| Compose | Prometheus, Alertmanager, Grafana, node-exporter, cAdvisor, postgres/redis/blackbox exporters; all UIs on 127.0.0.1 | No Loki/Tempo/log shipper (fine); signer not scraped; 6 services without healthcheck |
| Metrics | 13 custom `sp_*` metrics on the default registry; route label = Fiber template | No `realm` label anywhere; `sp_device_outbox_pending{device}` is per-device; no chain, audit, proof-pack, scorecard or SOS-latency metrics |
| Logging | zerolog JSON on stdout (api/worker), slog JSON (signer); request id middleware | Field names differ (`trace_id` vs `request_id`, `time`/`message` vs `time`/`msg`); raw `path` and client `ip` logged; no realm; no log redaction; ~8 h of API logs at load-test traffic |
| Grafana | 3 file-provisioned dashboards, Prometheus + Alertmanager datasources, local admin password | No realm variable; no integrity, notification or Keycloak dashboard |
| Alerting | 28 rules, one e-mail receiver, 2 inhibit rules; separate in-app `ops_alert_rules` pipeline | No chain/audit/Keycloak/signer alert; no SLO burn rate; no inhibition from Postgres down; 28 rules is noisy |
| Health | API `/health` (DB+Redis), `/ready` (DB+Redis+MinIO), worker `/health`, signer `/health` | Redis down returns 503 although the API keeps working; no `degraded` state that stays ready |
| Web | Two React error boundaries, `console.error` only | No error reporting, no web-vitals (acceptable for v1) |
| Mobile | Local error ring buffer (20 entries) shipped in a 15-min health beacon; no crash SDK | Beacon payload types do not match the backend struct (likely 400 on every beacon); stacks truncated to 6 lines; no obfuscation/symbols |
| PII | Audit-log body redaction deny-list; recipients not logged by the worker; PIN never logged (searched) | Deny-list covers the audit table only, not stdout logs; no lat/long or phone rules |
| Jobs | `sp_job_runs_total`, `sp_job_last_success_timestamp_seconds`, backup gauge, ops events | Chain break found by the signer is a log line only |

---

## 1. Logging

### 1.1 Exists

- API and worker: zerolog to stdout, JSON, fields `time` (zerolog default), `level`, `message`, plus
  `service="securepatrol"` and `mode=api|worker` on every line (`backend/cmd/securepatrol/main.go:66-68`).
  No custom field names are set for the main process (searched `zerolog.TimestampFieldName`,
  `MessageFieldName`, `LevelFieldName` in `backend/`; only `cmd/garda-host-agent/main.go:178` sets
  `TimeFieldFormat`).
- Request log, one line per request: `trace_id` (the request id), `method`, `path` (raw path),
  `status`, `duration_ms`, `user_id` (Keycloak `sub`), `ip`; level by status
  (`backend/internal/middleware/logger.go:27-45`). `user_id` is `Principal.Subject`
  (`backend/internal/middleware/auth.go:421`), not an e-mail.
- Request id: Fiber `requestid` middleware (`backend/cmd/securepatrol/main.go:185`). The panic handler
  logs it as `request_id` (`main.go:191-192`); the worker logs `request_id` of the API call that caused
  a delivery (`backend/internal/notification/worker.go:208-212`). The request logger calls the same id
  `trace_id` (`logger.go:35,38`).
- Signer: `slog.NewJSONHandler` with default options (`backend/cmd/signer/main.go:143`), so fields
  are `time`, `level`, `msg`.
- Redaction: `sensitiveKeys` / `RedactJSON` redact request bodies stored in the **audit table**
  (`backend/internal/middleware/audit.go:175-182`). Nothing redacts stdout logs (searched `Redact`,
  `ReplaceAttr`, `redact` in `backend/`: only `audit.go`, `config/features.go:97-105`,
  `kcadmin/client.go:267-269`, all scoped to their own messages).
- Worker delivery log has `id, event, channel, lane, attempt, request_id`; recipient (phone/e-mail) is
  not a field (`worker.go:208-212`). The send error text is logged (`worker.go:247,267`).
- Retention: Docker `json-file`, 5 x 10 MB per container (`infra/docker-compose.yml:9-13`, same anchor
  in `docker-compose.app.yml:9-13` and `docker-compose.ops.yml:6-10`). nginx access log uses
  `$request` (includes query string) (`infra/nginx/nginx.conf:22-26`); the patrol WebSocket ticket
  location disables it (`nginx.conf:153-154`).

### 1.2 Missing

- One field vocabulary across api, worker and signer.
- `realm` and `route` (template) on request lines. `path` holds UUIDs and is the only route field.
- A single redaction point for stdout logs. Phone numbers, lat/long and tokens are kept out today only
  because no call site happens to log them (searched `.Str("phone"`, `lat`, `lng`, `pin`, `token`,
  `secret` in `backend/`: no hits in log calls).
- Volume control: every `/health` (compose healthcheck every 15 s, `docker-compose.app.yml:178-184`)
  and every `/metrics` scrape (every 15 s, `infra/prometheus/prometheus.yml.tmpl:6,30-33`) writes a
  request line; 8 lines/min of noise.
- Retention is size-based and short. Arithmetic at the load-test pace (about 5 req/s,
  `docs/load-test.md:29`): 5 x 86 400 = 432 000 lines/day x ~350 B = ~150 MB/day against a 50 MB cap
  = **about 8 hours** of API logs.

### 1.3 Add

**Field contract** (api, worker, signer, host agent):

| Field | Type | Notes |
|---|---|---|
| `ts` | RFC 3339 UTC, ms | `zerolog.TimestampFieldName = "ts"`; slog `ReplaceAttr` renames `time` |
| `level` | `debug\|info\|warn\|error` | unchanged |
| `msg` | string | `zerolog.MessageFieldName = "msg"` (slog already uses `msg`) |
| `service`, `mode` | string | keep (`main.go:68`); signer sets `mode=signer` |
| `request_id` | string | rename `trace_id` in `logger.go:38`; one name everywhere |
| `realm` | string | caller's token realm (`Principal.Realm`, `auth.go:44`); `none` if unauthenticated |
| `user_id` | string | Keycloak `sub` only; never username or e-mail (`Principal.Username` stays out) |
| `route` | string | `c.Route().Path` (template), same value as the metric label |
| `method`, `status`, `duration_ms` | | unchanged |
| `site_id`, `device_id` | UUID | allowed on business lines; not PII on their own |
| `ip` | string | only on 401/403/429 lines (security investigation); dropped elsewhere |

Drop `path` from the request line (keep it at `debug`). Skip 2xx lines for `/health`, `/ready`,
`/metrics`.

**Redaction in one place**: new package `backend/internal/logx`:

- `logx.Writer(io.Writer)`: an `io.Writer` wrapped around `os.Stdout` for zerolog. Each line is one JSON
  object; it decodes, redacts, re-encodes. Cost is one decode per line, fine at < 100 lines/s.
  zerolog hooks cannot remove fields, so a writer is the only single point.
- `logx.ReplaceAttr`: the same rules as a slog `ReplaceAttr` for the signer.
- `logx.SensitiveKeys`: the deny-list moves here from `middleware/audit.go:178-182`, and
  `RedactJSON` uses it, so the audit table and the logs share one list.

Deny-list (key match, case-insensitive, substring unless noted):
`password, secret, token, pin, authorization, api_key, apikey, credential, id_number, endpoint, p256dh,
phone, msisdn, recipient, email, lat, lng, lon, latitude, longitude, client_secret`; exact: `auth, to`.
Value scrubbers on `msg` and `error`: JWT (`eyJ[\w-]+\.[\w-]+\.[\w-]+` -> `[jwt]`), Indonesian mobile
numbers (`(\+?62|0)8\d{7,12}` -> `[phone]`), `Bearer \S+` -> `Bearer [redacted]`.
Lat/long: never logged; if a line needs a place, log `site_id`. A unit test feeds a line with every
deny-listed key and asserts none survives.

**Retention**: raise the `x-logging` anchor for `api` and `notification-worker` to
`max-size: 50m, max-file: 10` (500 MB each). With probe lines skipped, 1 realm at ~1 req/s average
(30 MB/day) keeps ~16 days; 10 realms at ~5 req/s keeps ~3 days. Target: 14 days for 1 realm.

**Loki?** No, at 1 or 10 realms. On one box `docker compose logs api | jq 'select(.request_id=="…")'`
answers every question Loki would, and Loki + Alloy cost ~300-500 MB RAM and another volume to back up.
Revisit only if TAQ-38 managed hosting puts many boxes under one operator; then one central Loki at the
operator, not one per box. **Tempo**: no; `request_id` already links API line -> notification delivery.

---

## 2. Metrics

### 2.1 Exists

- Default registry: `metrics.RegisterAPI(prometheus.DefaultRegisterer)` (`main.go:184`) and
  `RegisterWorker` (`main.go:243`); Go and process collectors (`backend/internal/metrics/metrics.go:139-152`).
- Middleware `metrics.Fiber()` mounted before the logger (`main.go:186`); route label is
  `c.Route().Path` (template), `unmatched` if empty (`metrics.go:168-171`); method copied to fix the
  buffer-alias bug (`metrics.go:172-176`, test `metrics_test.go:97`).
- Fiber falls back to the raw path when the context has no route
  (`fiber/v2@v2.52.16/ctx.go:1654-1662`). Inside an `app.Use` middleware a route is always set, so the
  label stays bounded in practice; no test covers an unmatched path (`metrics_test.go:16`, `:39`, `:71`,
  `:97` are the only tests).
- ~170 distinct route registrations (counted `.Get/.Post/.Put/.Patch/.Delete("/` in
  `internal/handler/app.go`, `handler.go`, `cmd/securepatrol/main.go`).

| Metric | Type | Labels | Process | Defined |
|---|---|---|---|---|
| `sp_http_requests_total` | counter | method, route, status | api | `metrics.go:33-36` |
| `sp_http_request_duration_seconds` | histogram (12 buckets) | method, route | api | `metrics.go:39-43` |
| `sp_notifications_total` | counter | channel, event, result | worker | `metrics.go:46-49` |
| `sp_push_sent_total` | counter | kind, event, result | both | `metrics.go:54-57` |
| `sp_notification_queue_depth` | gauge | lane | worker | `metrics.go:60-63` |
| `sp_notifications_failed_total` | counter | event | worker | `metrics.go:66-69` |
| `sp_sos_unacknowledged` | gauge | — | worker | `metrics.go:72-75` |
| `sp_worker_heartbeat_timestamp_seconds` | gauge | — | worker | `metrics.go:78-81` |
| `sp_job_runs_total` | counter | job, result | worker | `metrics.go:84-87` |
| `sp_job_last_success_timestamp_seconds` | gauge | job | worker | `metrics.go:90-93` |
| `sp_device_outbox_pending` | gauge | **device** (device ID) | api | `metrics.go:97-100`, set `handler/telemetry.go:87` |
| `sp_retention_items_total` | counter | kind, result | worker | `metrics.go:106-109` |
| `sp_backup_last_success_timestamp_seconds` | gauge | — | worker | `metrics.go:113-116` |
| `sp_tenancy_errors` | gauge | — | api | `metrics.go:121-124` |

Off-site backup writes `sp_offsite_*` textfile metrics read by node-exporter
(`infra/docker-compose.ops.yml:129-134`). `channel` values: `email`, `whatsapp`
(`notification/registry.go:93,104`), `webpush`, `fcm` (`repository/push.go:17-18`); `event` has 16 values
(`notification/notifier.go:28-69`). Scheduler jobs (14) are listed in `jobs/scheduler.go:87-101`.

`realm` is not a label on any metric (searched `realm` in `backend/internal/metrics/`).

Business signals today:

| Signal | Metric today | Evidence |
|---|---|---|
| Chain hash verify/break (TAQ-60 per-record view, TAQ-17 chain) | none. Verify runs only on request (`handler/chain_verify.go:244`), in proof-pack collection (`proofpack/collect.go:278`) and offline (`cmd/garda-verify/main.go:134`); the signer refuses a broken site and logs it (`cmd/signer/main.go:218-226`) | no scheduled verify, no counter |
| Audit log integrity | none. `audit_log` is append-only by trigger (`migrations/005_be_security.up.sql:32`); a failed audit insert is a log line (`middleware/audit.go:150-151`) | no hash chain on `audit_log` |
| Proof-pack PDF (TAQ-20) | `sp_job_runs_total{job="proof_packs"}` only | `jobs/scheduler.go:96` |
| SLA scorecard (TAQ-28) | inside `monthly_recap` job (`jobs/scheduler.go:95,413`) | no own metric |
| FCM (TAQ-9) | `sp_push_sent_total{kind="fcm"}` | `notification/worker.go:281` |
| WhatsApp (TAQ-65 is the share button; delivery channel) | `sp_notifications_total{channel="whatsapp"}` | `worker.go:284` |
| SMTP | `sp_notifications_total{channel="email"}` | `worker.go:284` |
| SOS / lifeline (TAQ-61 is the banner UI, `PROGRESS.md:216`) | `sp_sos_unacknowledged`, `sp_notification_queue_depth{lane="sos"}` | no delivery latency |
| Daily anchor (TAQ-22) | `sp_job_runs_total{job="chain_anchor"}` + `sp_notifications_total{event="chain_anchor"}` | `jobs/anchor.go:30-66` |
| Signer | not scraped; no `/metrics` (`cmd/signer/main.go:181-201` serves `/health`, `/pubkey`, `/sign`) | `PROGRESS.md:214` lists "Prometheus alert on signer down" as open |

### 2.2 Missing

- `realm` on request, notification and business metrics.
- A bounded replacement for `sp_device_outbox_pending{device}`: one series per tablet, never deleted
  after a device is revoked (gauge vec, no `Delete` call; searched `DeviceOutboxPending` in `backend/`).
- Business SLIs: chain verify result, audit integrity, proof-pack outcome, SOS delivery latency,
  notification send latency.
- Recording rules (none in `infra/prometheus/alerts.yml`; searched `record:`).

### 2.3 Add

**RED (HTTP):** keep the two existing metrics. Add `realm` to `sp_http_requests_total` only, not to the
histogram (latency per realm is rarely needed and costs 15 series per route per realm, see §8).
Set it in `metrics.Fiber()` after `c.Next()` from `c.Locals("principal")` (set during `Next`,
`auth.go:420`). Value normalisation: one of the configured realms (`KEYCLOAK_REALMS`), else `other`;
`none` without a principal. Add a test for an unmatched path (expect a fixed label, not the raw path).

**USE:** already covered by node-exporter, cAdvisor, postgres-exporter, redis-exporter and MinIO
cluster metrics (`prometheus.yml.tmpl:47-67`). Add only: scrape the signer (`signer:9092/metrics`).

**Cardinality budget** (per box):

| Label | Allowed | Cap / rule |
|---|---|---|
| `realm` | yes | closed set from `KEYCLOAK_REALMS` + `other` + `none`; hard cap 20 realms per box, startup warns above |
| `route` | yes | Fiber template only (~170) |
| `method`, `status` | yes | status as code; ~5 per route in practice |
| `channel`, `event`, `lane`, `result`, `job`, `kind` | yes | enums in code |
| `user_id`, `guard_id`, `device_id`, `site_id` | **no** | unbounded or grows with customers |
| raw path, query, hash, sequence number, key id | **no** | unbounded / chain content (§10) |
| error text | **no** | use a `reason` enum |

Total target: < 20k active series per box at 10 realms (measure with `prometheus_tsdb_head_series`).

**New metrics** (prefix `sp_` per D-030; registry as today):

| Metric | Type | Labels | Where | Set when |
|---|---|---|---|---|
| `sp_chain_verify_runs_total` | counter | realm, source=`scheduled\|online\|proofpack`, result=`valid\|unproven\|broken\|error` | worker, api | after each `chainproof.Verify` / `repository.VerifyChain` |
| `sp_chain_break_detected` | gauge 0/1 | realm | worker | scheduled verify; 1 while any site of the realm is broken |
| `sp_chain_last_verified_timestamp_seconds` | gauge | realm | worker | oldest per-site last good verify in the realm |
| `sp_signer_last_tick_timestamp_seconds` | gauge | — | signer | `lastOK` store (`cmd/signer/main.go:230`) |
| `sp_signer_sign_errors_total` | counter | reason=`broken_chain\|heads_lost\|db\|other` | signer | `SignDue` error (`cmd/signer/main.go:218-229`) |
| `sp_signer_state_problems` | gauge | — | signer | `len(state.Problems())` |
| `sp_audit_write_failures_total` | counter | — | api | `middleware/audit.go:150` |
| `sp_audit_guard_ok` | gauge 0/1 | — | worker | job checks the append-only trigger exists in `pg_trigger` |
| `sp_proofpack_generated_total` | counter | realm, status=`signed\|unsigned_tail\|broken\|error` | worker | `RunProofPacks` per pack |
| `sp_scorecard_runs_total` | counter | realm, result=`ok\|error\|empty` | worker | `siteScorecard` (`jobs/scorecard.go:132`) |
| `sp_sla_breaches_total` | counter | realm, kind=`late\|missed` | worker | `sla_check` job |
| `sp_sos_delivery_seconds` | histogram (1,5,15,30,60,120,300,900) | channel | worker | SOS created -> first `sent` per channel |
| `sp_notification_send_seconds` | histogram (0.1..30) | channel | worker | around `w.send` (`worker.go:214`) |
| `sp_device_outbox_pending_sum` | gauge | realm | api | replaces `sp_device_outbox_pending{device}` |
| `sp_device_beacons_total` | counter | realm, result=`ok\|rejected` | api | `deviceTelemetry` (catches §6 contract drift) |

Add `realm` (site's realm, not caller's) to `sp_notifications_total`, `sp_push_sent_total` and
`sp_sos_unacknowledged`. Two kinds of realm, stated once: request metrics carry the **caller's** token
realm; business metrics carry the **site's** realm (`sites.keycloak_realm`).

**Recording rules** (new group `securepatrol-slo` in `alerts.yml`):

```yaml
- record: sp:http_requests:rate5m          # and :rate30m, :rate1h, :rate6h
  expr: sum by (realm) (rate(sp_http_requests_total{route!~"/health|/ready|/metrics"}[5m]))
- record: sp:http_errors:rate5m            # and :rate30m, :rate1h, :rate6h
  expr: sum by (realm) (rate(sp_http_requests_total{status=~"5..",route!~"/health|/ready|/metrics"}[5m]))
- record: sp:sos_delivery_slow:ratio_rate5m # and 30m, 1h, 6h
  expr: 1 - (sum(rate(sp_sos_delivery_seconds_bucket{le="60"}[5m])) / sum(rate(sp_sos_delivery_seconds_count[5m])))
```

---

## 3. Dashboards

### 3.1 Exists

Provisioned from files, folder *GARDA*, UI edits not saved (`infra/grafana/provisioning/dashboards/securepatrol.yml:5-14`).
Datasources Prometheus and Alertmanager (`infra/grafana/provisioning/datasources/prometheus.yml:3-20`).

| File | Title | Panels | Variables |
|---|---|---|---|
| `overview.json` | GARDA — Overview (`:3`) | Unacked SOS (`:44`), worker heartbeat age (`:109`), failed notifications 24 h (`:178`), API up (`:244`), notifications by channel/result (`:334`), queue depth (`:400`), RPS by status (`:479`), latency p50/95/99 (`:545`), 5xx ratio (`:629`), slowest routes (`:696`) | none (`:20-22`) |
| `jobs-backups.json` | GARDA — Jobs, backups, certificates (`:3`) | DB backup age (`:45`), off-site age (`:114`), last off-site run (`:183`), restic check (`:260`), job runs (`:350`), time since success (`:416`), cert expiry (`:495`), probe success (`:565`) | none |
| `host.json` | GARDA — Host & containers (`:3`) | root disk, memory, load, uptime, filesystems, CPU (`:44-398`), container memory/CPU/restarts (`:460-610`), targets up (`:658`), Postgres connections and size (`:738,804`), Redis memory (`:870`), MinIO bucket usage (`:936`) | none |

### 3.2 Missing

Realm filter; integrity view; notification channel health and latency; Keycloak; Postgres beyond
connections/size; SLA/field inputs; SLO error budget.

### 3.3 Add

| Dashboard | File | Extends / new | Panels |
|---|---|---|---|
| GARDA — Overview (per customer) | `overview.json` | extend | `realm` variable (`label_values(sp_http_requests_total, realm)`, multi, include All); RPS and 5xx ratio by realm; unacked SOS by realm; error budget remaining (API, SOS delivery); move the Notifications row to the new dashboard |
| GARDA — Integrity | `integrity.json` | new | chain break per realm (stat, red on 1); age of last good verify per realm; verify runs by source/result; signer last tick age; signer errors by reason; signer state problems; audit write failures (24 h); audit guard ok; anchor job last success + `chain_anchor` notification results; proof packs by status. No hashes, seq numbers or key ids |
| GARDA — Notifications | `notifications.json` | new (from overview row) | sends by channel/result; failure ratio per channel; send latency p95 per channel; SOS delivery latency p50/p95 and % < 60 s; queue depth by lane; FCM `gone` rate; permanent failures by event; `realm` variable |
| GARDA — Host & containers | `host.json` | extend | new row **Keycloak**: `up{job="keycloak"}`, HTTP rate/5xx from `http_server_requests_seconds_*`, JVM heap, DB pool; login success/failure by realm if event metrics are enabled (§4.3). New row **Postgres**: `pg_up`, commits/rollbacks, deadlocks, cache hit ratio, longest transaction (`pg_stat_activity_max_tx_duration`). **Storage**: MinIO free capacity, S3 error rate, backups bucket size. Metric names to confirm against the live `/auth/metrics` and exporter output |
| GARDA — Field operations | `field-ops.json` | new | SLA breaches by realm/kind; `sla_check` and `patrol_not_started` job health; scorecard runs by result; device beacons ok/rejected by realm; outbox pending sum by realm; retention items by kind/result |
| GARDA — Jobs, backups, certificates | `jobs-backups.json` | keep | add realm-less proof-pack and scorecard job rows only if not in Field operations |

---

## 4. Alerting

### 4.1 Exists

- 28 rules in four groups (`infra/prometheus/alerts.yml:5,56,106,153`; counted `- alert:`), no
  recording rules. Severities `critical` / `warning` (`alerts.yml:2`).

| Group | Rules (severity) |
|---|---|
| safety (`:5-54`) | WorkerHeartbeatStale (c), WorkerHeartbeatMissing (c), SOSUnacknowledged (c), TenancyDataInconsistent (c), NotificationsFailing (c, no `for:`), NotificationErrorRateHigh (w), NotificationQueueBacklog (w) |
| jobs (`:56-104`) | BackupStale (c), BackupMetricMissing (w, `for: 30h`), OffsiteBackupStale (c), OffsiteBackupFailed (c), OffsiteCheckFailed (w), JobNotSucceeding (w) |
| api (`:106-151`) | TargetDown (w), APIDown (c), API5xxRateHigh (w), APILatencyHigh (w), PublicEndpointDown (c), CertificateExpiresSoon (w, 21 d, `:141-146`), CertificateExpiresVerySoon (c, 7 d, `:147-151`) |
| host (`:153-209`) | DiskAlmostFull (w, 85 %), DiskCriticallyFull (c, 95 %), ContainerRestarting (w), ContainerMemoryNearLimit (w), PostgresDown (c), PostgresConnectionsHigh (w), RedisDown (c), HostMemoryLow (w) |

- Alertmanager: one receiver `operator-email` to `ALERT_EMAIL_TO`, `group_by: [alertname, severity]`,
  repeat 12 h, critical 1 h (`infra/alertmanager/alertmanager.yml.tmpl:12-22,31-37`). Inhibit: APIDown
  -> PublicEndpointDown, API5xxRateHigh; WorkerHeartbeatMissing -> WorkerHeartbeatStale (`:24-29`).
  Without SMTP settings a `null` receiver is used (`alertmanager-noemail.yml:4-8`,
  `entrypoint.sh:7-14`). CI validates with promtool/amtool (`.github/workflows/ci-infra.yml:256-276`).
- Second pipeline, in-app: ops events `ops_backup_failed`, `ops_backup_stale`, `ops_sos_undelivered`,
  `ops_job_failing`, `ops_update_stuck` (`notification/notifier.go:59-70`) to recipients in
  `ops_alert_rules` set by platform-admin (D-027, `DECISIONS.md:235-240`). Raised from
  `jobs/backup.go:155,192`, `jobs/scheduler.go:255`, `notification/worker.go:290`.
- No Keycloak-specific, MinIO-specific, signer, chain or audit alert (only the generic TargetDown).

### 4.2 Missing

Chain break, audit integrity, Keycloak down as critical, signer down (`PROGRESS.md:214`), SLO burn
rate, inhibition from Postgres down, `realm` on alerts. Backup staleness is alerted by both pipelines
(`alerts.yml:59-66` and `jobs/backup.go:192`); keep both, they reach different people (operator vs
platform-admin in the app), but say so in the runbook.

### 4.3 Add

**Target set: 16 alert names (19 rules), down from 28.** Dropped rules move to dashboards.

| # | Alert | Expr sketch | `for:` | Severity | Replaces |
|---|---|---|---|---|---|
| 1 | WorkerDown | `absent(sp_worker_heartbeat_timestamp_seconds) or time() - max(sp_worker_heartbeat_timestamp_seconds) > 120` | 2m | critical | WorkerHeartbeatStale, WorkerHeartbeatMissing |
| 2 | SOSUnacknowledged | `max by (realm) (sp_sos_unacknowledged) > 0` | 5m | critical | same, + realm |
| 3 | SOSDeliveryBurnRate | fast: `sp:sos_delivery_slow:ratio_rate1h > 14.4*0.01 and sp:sos_delivery_slow:ratio_rate5m > 14.4*0.01`; slow: 6h/30m at `6*0.01` | 2m / 15m | critical / warning | new (SLO 99 % of SOS sends < 60 s) |
| 4 | ChainBreakDetected | `max by (realm) (sp_chain_break_detected) == 1` | 0m | critical | new |
| 5 | ChainVerifyStale | `time() - min by (realm) (sp_chain_last_verified_timestamp_seconds) > 3*3600` | 15m | warning | new |
| 6 | AuditIntegrityFailure | `sp_audit_guard_ok == 0 or increase(sp_audit_write_failures_total[15m]) > 0` | 0m | critical | new |
| 7 | PostgresDown | `pg_up == 0` | 2m | critical | same |
| 8 | ServiceDown | `up{job=~"api\|keycloak\|signer\|minio"} == 0 or label_replace(redis_up == 0, "job", "redis", "", "")` | 2m | critical | APIDown, RedisDown; adds Keycloak, signer, MinIO |
| 9 | ExporterDown | `up{job!~"api\|keycloak\|signer\|minio"} == 0` | 5m | warning | TargetDown |
| 10 | PublicEndpointDown | `probe_success == 0` | 3m | critical | same |
| 11 | APIAvailabilityBurnRate | fast: `sp:http_errors:rate1h / sp:http_requests:rate1h > 14.4*0.005` and same on 5m; slow: 6h/30m at `6*0.005` | 2m / 15m | critical / warning | API5xxRateHigh (SLO 99.5 % / 30 d); APILatencyHigh -> dashboard |
| 12 | BackupFailedOrStale | `label_replace(time() - max(sp_backup_last_success_timestamp_seconds) > 26*3600, "backup","db","","") or label_replace(time() - sp_offsite_backup_last_success_timestamp_seconds > 26*3600, "backup","offsite","","") or label_replace(sp_offsite_backup_last_result == 0, "backup","offsite","","")`; second rule, warning: `sp_offsite_check_last_result == 0` | 0m | critical (+1 warning rule) | BackupStale, BackupMetricMissing, OffsiteBackupStale, OffsiteBackupFailed, OffsiteCheckFailed |
| 13 | NotificationChannelFailing | `sum by (channel) (rate(sp_notifications_total{result="failed"}[15m]) + rate(sp_push_sent_total{kind="fcm",result="failed"}[15m])) / clamp_min(sum by (channel) (rate(sp_notifications_total[15m])),1e-9) > 0.2 and sum by (channel) (increase(sp_notifications_total[15m])) >= 5`, plus `sum by (event) (increase(sp_notifications_failed_total{event="sos"}[15m])) > 0` | 10m / 0m | critical | NotificationsFailing, NotificationErrorRateHigh, NotificationQueueBacklog (-> dashboard) |
| 14 | DiskAlmostFull | existing expr `> 0.85` | 10m | critical | DiskAlmostFull, DiskCriticallyFull |
| 15 | CertificateExpiresSoon | `< 21` days warning; `< 7` days critical (two rules) | 0m | warning / critical | both cert rules |
| 16 | JobNotSucceeding | existing (`alerts.yml:96-104`) | 0m | warning | same |

Keep `TenancyDataInconsistent` only if the owner wants it in Alertmanager; default: move it to an ops
event (`ops_tenancy_inconsistent`) since a platform-admin fixes it in the app. Dropped to dashboards:
ContainerRestarting, ContainerMemoryNearLimit, HostMemoryLow, PostgresConnectionsHigh, APILatencyHigh,
NotificationQueueBacklog.

The NotificationChannelFailing expression above is a sketch: `sp_push_sent_total` uses `kind`, not
`channel`; the rule needs `label_replace(..., "channel", "$1", "kind", "(.*)")` before the `+`.

**Keycloak login failures**: Keycloak 26 can export user-event metrics with a `realm` tag
(`KC_EVENT_METRICS_USER_ENABLED=true`, `KC_EVENT_METRICS_USER_TAGS=realm`); verify the option names
on 26.8 before relying on them. Dashboard only, no alert in v1.

**Alertmanager**:

```yaml
route:
  receiver: operator-email
  group_by: [alertname, realm, severity]
  group_wait: 30s
  group_interval: 5m
  repeat_interval: 12h
  routes:
    - matchers: ['severity="critical"']
      receiver: operator-email
      group_wait: 10s
      repeat_interval: 1h
    # Per-customer routing, off by default (open question 2):
    # - matchers: ['realm="acme"']
    #   receiver: acme-ops
inhibit_rules:
  - source_matchers: ['alertname="PostgresDown"']
    target_matchers: ['alertname=~"ServiceDown|WorkerDown|PublicEndpointDown|APIAvailabilityBurnRate|SOSDeliveryBurnRate|JobNotSucceeding|BackupFailedOrStale|NotificationChannelFailing|AuditIntegrityFailure|ChainVerifyStale"']
  - source_matchers: ['alertname="ServiceDown"', 'job="api"']
    target_matchers: ['alertname=~"PublicEndpointDown|APIAvailabilityBurnRate"']
  - source_matchers: ['alertname="WorkerDown"']
    target_matchers: ['alertname=~"SOSDeliveryBurnRate|NotificationChannelFailing|JobNotSucceeding|ChainVerifyStale"']
  - source_matchers: ['alertname="CertificateExpiresSoon"', 'severity="critical"']
    target_matchers: ['alertname="CertificateExpiresSoon"', 'severity="warning"']
```

Never inhibit `SOSUnacknowledged` or `ChainBreakDetected`: both are true regardless of the cause.
Dedup is Alertmanager's own (same label set = one alert); the subject already carries
`SERVER_HOST` (`alertmanager.yml.tmpl:37`); add `{{ .CommonLabels.realm }}`.

**Split between the two pipelines** (one sentence in the runbook): Alertmanager answers "is the
platform working" for the operator; `ops_alert_rules` answers "an app event needs a person" for
platform-admins. Chain break goes to both: Alertmanager carries only "break in realm X", the app event
(`ops_chain_break`, new) links to the audit UI.

---

## 5. Health probes

### 5.1 Exists

- API `/health`: pings Postgres and Redis (3 s); both ok -> 200 `ok`, either fails -> **503**
  `degraded` (`backend/internal/handler/health.go:15-44`).
- API `/ready`: Postgres, Redis, MinIO (photos bucket) in parallel; any fails -> 503 `not_ready`
  (`health.go:49-85`; MinIO ping is `BucketExists`, `internal/storage/minio.go:266-269`).
- Both are proxied publicly, access log off (`infra/nginx/nginx.conf:127-138`, D-030
  `DECISIONS.md:261-262`). The comment in `main.go:204-206` says nginx proxies only `/api/` and
  `/health`; it is stale (`/ready` is proxied too).
- Compose: api healthcheck `/health` (`docker-compose.app.yml:178-184`); blackbox probes
  `https://SERVER_HOST/health` and `/` (`prometheus.yml.tmpl:75-85`).
- Worker `/health`: 200 only if dispatcher and scheduler ticked within the stale window, else 503
  `stalled` (`main.go:259-262,279-292`; window `main.go:325`).
- Signer `/health`: 503 if no successful tick in `3*interval+30s` or high-water state problems
  (`cmd/signer/main.go:182-193`); healthcheck `signer healthcheck` (`docker-compose.app.yml:245-246`).
- Keycloak `/auth/health/ready` on management port 9000 (`docker-compose.yml:178-198`).
- Healthchecks: **with**: postgres (`docker-compose.yml:43`), redis (`:75`), minio (`:107`), keycloak
  (`:191`), api (`app.yml:178`), notification-worker (`:212`), signer (`:245`), web (`:283`), nginx
  (app override `:315`), prometheus (`ops.yml:54`), alertmanager (`:84`), grafana (`:113`),
  backup-offsite (`:242`). **Without**: minio-init (one-shot), nginx in infra-only mode
  (`docker-compose.yml:204-214`), node-exporter, cadvisor, postgres-exporter, redis-exporter,
  blackbox-exporter (`ops.yml:122-195`).
- Redis is optional at runtime: the rate limiter fails open (`middleware/ratelimit.go:76-79`), the
  worker falls back to Postgres polling (`notification/worker.go:386`). Only API start-up refuses
  without Redis (`main.go:123-126`).

### 5.2 Missing

A state between "ok" and "503". Today Redis down makes `/health` 503, so the public probe fires
PublicEndpointDown and compose marks the api unhealthy while the API still serves requests.
Exporters have no healthcheck (acceptable: `up` covers them).

### 5.3 Add

**Contract** (API; same JSON shape for worker and signer):

- `GET /health` = liveness + summary. 200 for `healthy` and `degraded`, 503 only for `unhealthy`.
  Body: `{"status":"healthy|degraded|unhealthy","version":"…","degraded":["redis","minio"]}`. Public,
  names only, no error text (as today, `health.go:20`).
- `GET /ready` = can serve traffic. 200 unless Postgres is unreachable or migrations are not applied.
  Same body. Never calls external services (SMTP, WhatsApp, FCM) from a probe.
- Probe timeouts stay 3 s per dependency, run in parallel (as `/ready` does today).

| Dependency failure | API state | Ready | User effect |
|---|---|---|---|
| Postgres down | unhealthy | no | nothing works |
| Redis down | degraded | yes | no rate limiting (fails open), slower notification wake-up |
| MinIO down | degraded | yes | photo upload/view and proof-pack PDF fail; check-ins without photos work |
| Keycloak down | degraded | yes | new logins and token refresh fail; valid tokens keep working until expiry (verify JWKS caching) |
| Signer down | degraded | yes | exports carry an unsigned tail and say why (`handler/chain_verify.go:174-177`) |
| SMTP / WhatsApp / FCM failing | — (worker: degraded) | yes | from the worker's last send results per channel, not a probe |
| Worker stalled | — (worker: unhealthy) | worker no | no notifications, no jobs |

Keycloak and signer checks are cheap internal GETs (`keycloak:9000/auth/health/ready`,
`signer:9092/health`) cached for 15 s so the public `/health` cannot be used to hammer them.

```mermaid
stateDiagram-v2
    [*] --> Healthy
    Healthy --> Degraded: Redis, MinIO, Keycloak or signer check fails
    Degraded --> Healthy: all optional checks pass
    Healthy --> Unhealthy: Postgres ping fails
    Degraded --> Unhealthy: Postgres ping fails
    Unhealthy --> Degraded: Postgres ok, an optional check still fails
    Unhealthy --> Healthy: Postgres ok, all checks pass
    note right of Degraded: /health 200, /ready 200
    note right of Unhealthy: /health 503, /ready 503
```

Also add `sp_health_state{component}` (gauge: 0 healthy, 1 degraded, 2 unhealthy; component is a fixed
enum) so Grafana shows the same state the probe returns.

---

## 6. Mobile crash + telemetry

### 6.1 Exists

- No crash SDK (searched `sentry`, `crashlytics` in `mobile/pubspec.yaml`; dependencies
  `mobile/pubspec.yaml:10-33`). Firebase is used for push only (`pubspec.yaml:31-32`).
- Error capture: `runZonedGuarded`, `FlutterError.onError`, `PlatformDispatcher.instance.onError`
  write to `ErrorLog` (`mobile/lib/main.dart:25-43`). `ErrorLog` is a ring buffer of 20 entries
  `{at, src, error (300 chars), stack (6 lines, 800 chars)}` in the encrypted kv cache
  (`mobile/lib/core/services/health.dart:36-63`).
- Logging: `debugPrint` only (`main.dart:29`, `core/database/local_db.dart:106`,
  `core/services/push_service.dart:407,419`); no logging package.
- Health beacon every 15 min while active and online, `POST /device/telemetry`
  (`health.dart:98-122`); payload `health.dart:125-145`; 404/405 back off 6 h, network errors 2 min,
  other errors are ignored until the next interval (`health.dart:148-163`).
- Backend stores only the **latest** beacon per device (`handler/telemetry.go:84`), 1/min per device,
  `errors` ≤ 10 x 500 chars (`telemetry.go:40-44,49-66`).
- Offline queue: SQLite `outbox` table (`core/database/local_db.dart:52-72`), kinds `clock_in,
  clock_out, session_start, scan, session_end, incident, defect, visitor, visitor_exit, sos, sos_ack`
  (`core/database/sync_service.dart:55-56`); SOS first, FIFO otherwise, idempotent replays, parked
  items after a retry limit, SOS never parked (`sync_service.dart:152-167`). Body, label and guard
  token columns are encrypted (`local_db.dart:16-17`).
- Release build: `flutter build apk --release` without `--obfuscate` or `--split-debug-info`
  (`.github/workflows/ci-mobile.yml:191-213`).

**Contract mismatch (likely bug, not tested end-to-end):** the app sends `sos_pending` as a bool
(`health.dart:82,135`), `outbox_paused` as a string (`health.dart:81,134`), `pin_failures` as a map
(`health.dart:85,140`) and `errors` as a list of objects (`health.dart:52-57,143`). The backend struct
expects `int`, `*bool`, `*int` and `[]string` (`handler/telemetry.go:25-33`) and parses with
`BodyParser` (`handler/handler.go:368-372`), which returns 400 `invalid_body` on a type mismatch.
The app ignores a 400 (`health.dart:155-162`). So beacons from current builds are probably rejected;
the integration test sends a backend-shaped body (`internal/integration/telemetry_test.go:17`).

### 6.2 Missing

Crash history (only the newest beacon survives), full stack traces with build id, obfuscation and
symbols, battery/network fields, a drop policy beyond "keep 20".

### 6.3 Add

**Pick: backend ingest endpoint** (no new service).

| Option | Runs on the box | RAM | Fits CSP / offline | Verdict |
|---|---|---|---|---|
| Sentry self-hosted | Kafka, ClickHouse, Snuba, Relay, Postgres, Redis, ~20 containers | 16 GB recommended | yes | far too heavy for one box |
| GlitchTip | web + worker + Postgres + Redis (can share) | ~0.5-1 GB | yes; needs `sentry_flutter` SDK | a second app to patch and back up for ~20 tablets |
| Backend ingest (`/device/crashes`) | existing api + Postgres | ~0 | yes | **chosen**: reuses device auth, rate limit, retention job |

- Endpoint `POST /device/crashes` (active device, no guard): body `{items:[{id (uuid), at, kind=crash|error|anr, fatal, message (≤ 300), stack (≤ 16 KB), build_id, app_version, app_build, os, os_version, device_class, battery_pct, charging, network=wifi|cellular|none}]}`,
  ≤ 20 items per call, idempotent on `id` (`ON CONFLICT DO NOTHING`, house rule for tablet creates).
  Table `device_crashes`, purged by the retention job after 90 days (new `RETENTION_CRASH_DAYS`).
  Metric `sp_device_crashes_total{realm, kind, fatal}`.
- Device side: keep `ErrorLog`, move it to its own SQLite table; cap 50 entries **and** 256 KB; when
  full drop the oldest non-fatal first, then oldest fatal; dedupe identical `message+top frame` within
  an hour into one entry with a `count`. Upload on reconnect (`connectivity_plus` online event) and on
  each beacon tick; delete rows on 2xx; keep on 4xx/5xx/network. Keep full stack (header lines with
  `build_id` are needed to symbolicate; today `take(6)` drops them, `health.dart:51`).
- Beacon: fix the contract first (§ Implementation order PR 1). Backend accepts both shapes for one
  release (bool or int, string or bool, map or int, objects or strings), then the app sends the
  documented shape (`docs/api.md:154`).
- Allowed fields: crash/error/ANR, message, stack, build id, app version/build, OS + version, device
  model class (`android-tablet`, RAM bucket), battery %, charging, network type, outbox counts, clock
  offset. **Forbidden**: guard name or id, PIN or PIN length, tokens, lat/long, photos, phone numbers,
  Wi-Fi SSID/BSSID, IMEI/serial/Android ID, free text from incidents or visitors. The device-side
  redactor runs before an entry is stored (same JWT/phone scrubbers as §1.3).
- Symbols: release builds use `--obfuscate --split-debug-info=build/symbols`; CI uploads
  `build/symbols` as a release artifact keyed by `build_id` (kept with the release, not on the box).
  Symbolication: the box stores the raw obfuscated trace; vendor staff export a crash and run
  `flutter symbolize -i trace.txt -d app.android-arm64.symbols`. Server-side symbolication on the
  customer box would need the Dart toolchain and every release's symbols on that box; not worth it for
  v1 (open question 5).

---

## 7. Multi-tenant

### 7.1 Exists

- One realm per client; sites carry `keycloak_realm`; vendor staff get `AllRealms`
  (`backend/internal/model/scope.go:9-14`, `handler/scope.go:63`).
- Monitoring is per box, localhost only, no fleet view (`docs/design-taq-38-hosting.md`, §1).
- Grafana has one org, local admin, no OAuth (`infra/docker-compose.ops.yml:99-106`; searched `GF_AUTH`
  and `anonymous` in `infra/`: none). Clients never see Grafana in v1 (bound to 127.0.0.1, `ops.yml:111-112`).
- No realm on metrics, logs or alerts (§1.1, §2.1).

### 7.2 Add

- `realm` on every request metric (counter) and every request log line (§1.3, §2.3); business metrics
  carry the site's realm.
- Dashboards filter by a `realm` variable (§3.3). Vendor staff (operator, `AllRealms`) see all realms;
  that is the only Grafana audience in v1.
- Alerts keep `realm` through aggregation (`max by (realm)`), it is in `group_by` and the e-mail
  subject. Per-customer routes exist as a commented pattern (§4.3), off by default.
- If clients ever get Grafana: one Grafana org per realm, each with a datasource behind
  `prom-label-proxy` enforcing `realm="<x>"` (Prometheus itself has no per-tenant auth). Not in v1.
- Client-facing integrity and SLA information stays in the app (scorecard, proof pack, audit UI),
  which already enforces realm scoping; Prometheus is operator-only.

---

## 8. Retention + sizing

### 8.1 Exists

Prometheus `--storage.tsdb.retention.time=30d`, `--storage.tsdb.retention.size=8GB`, mem limit 1 GB
(`infra/docker-compose.ops.yml:33,43-44`); scrape 15 s, cAdvisor 30 s, probes 60 s
(`prometheus.yml.tmpl:6,57,76,96`). Logs 5 x 10 MB per container (§1.1).

### 8.2 Arithmetic

Assumptions (measure on a real box with `prometheus_tsdb_head_series` before trusting them):
~1.5 bytes/sample on disk after compression, ~4 KB RAM per active series in the head block, 15 s
scrape = 5 760 samples/series/day.

Base series per box, independent of realms (rough): node ~1.5k, cAdvisor ~1k (many collectors disabled,
`ops.yml:150`), postgres-exporter ~0.5k, redis ~0.3k, Keycloak ~1k, MinIO ~1k, Prometheus +
Alertmanager ~1.2k, api/worker runtime + worker metrics ~0.5k, HTTP histogram without realm
(~120 routes in use x 15 series) ~1.8k. Total **~8.8k**.

Per realm: HTTP counter (~120 routes x ~3 statuses) ~360, notifications/push with realm ~60, business
metrics ~20. Total **~440 per realm**.

| | Series | Samples/day | Disk/day | 30 d disk | Head RAM | Prometheus RSS (approx.) |
|---|---|---|---|---|---|---|
| 1 realm | 8.8k + 0.44k = **9.2k** | 9.2k x 5 760 = 53 M | x 1.5 B = **80 MB** | **2.4 GB** | 9.2k x 4 KB = 37 MB | ~250-350 MB |
| 10 realms | 8.8k + 4.4k = **13.2k** | 76 M | **114 MB** | **3.4 GB** | 53 MB | ~300-400 MB |
| 10 realms, realm also on histogram | + 10 x 1.8k = **31k** | 179 M | 268 MB | **8.0 GB** (hits the 8 GB cap) | 124 MB | ~500 MB |

The last row is why `realm` goes on the counter only. Both planned rows fit the current 30 d / 8 GB /
1 GB limits; no change needed.

Logs (after §1.3: probe lines skipped, caps raised to 10 x 50 MB for api and worker):

| | API req/s (avg) | API log/day | Days kept in 500 MB |
|---|---|---|---|
| 1 realm | ~1 | ~30 MB | ~16 |
| 10 realms | ~5 (load-test pace, `docs/load-test.md:29`) | ~150 MB | ~3 |

At 10 realms, raise api to 10 x 200 MB (2 GB) for 14 days if the disk allows; still no Loki.

Mobile crashes: ≤ 50 entries x 16 KB per tablet on device; on the server ~20 tablets x a few
entries/day x 90 days is under 100 MB even at 10 realms.

---

## 9. Security

### 9.1 Exists

- Prometheus `127.0.0.1:9090`, Alertmanager `127.0.0.1:9093`, Grafana `127.0.0.1:3001`
  (`infra/docker-compose.ops.yml:52-53,82-83,111-112`); exporters publish no ports
  (`ops.yml:122-195`). Only nginx publishes on all interfaces: 80, 443, 9443
  (`docker-compose.app.yml:311-314`).
- API `/metrics` shares port 8080 with the API (`main.go:209`); nginx returns 404 for `/metrics`,
  `/api/metrics`, `/auth/metrics`, `/auth/health` (`infra/nginx/nginx.conf:117-124`). Keycloak
  metrics/health are on management port 9000, not published (`docker-compose.yml:178-182`).
- MinIO metrics are `MINIO_PROMETHEUS_AUTH_TYPE: public` on the internal network only
  (`docker-compose.yml:98-100`); nginx :9443 serves only the photos bucket (`nginx.conf:243-248`).
- Grafana: local admin from `GF_SECURITY_ADMIN_PASSWORD`, sign-up off, telemetry off
  (`ops.yml:99-106`). Anonymous access is not configured, so Grafana's default (off) applies.
- Alertmanager SMTP values never on a command line (`infra/alertmanager/entrypoint.sh:1-3`).

### 9.2 Missing

- A CI check that no observability port is bound to `0.0.0.0`.
- Explicit `GF_AUTH_ANONYMOUS_ENABLED: "false"` (relying on a default).
- Signer `/metrics` (new) shares a port with `POST /sign`; both internal, but `/sign` is reachable by any
  container on the network. Not an observability issue; noted for the signer owner.

### 9.3 Add

- Keep every observability UI on 127.0.0.1; access by SSH tunnel (runbook §8). Add to `ci-infra.yml`:
  render compose (`docker compose config`) and fail if any `ports:` of prometheus, alertmanager,
  grafana, exporters or signer lacks a `127.0.0.1:` prefix.
- `/metrics` stays internal: keep the nginx 404s; add `location = /ready` body check unchanged (status
  only). Do not add a Grafana reverse proxy through nginx in v1 (would also need an allowlist change,
  `DECISIONS.md:1820`).
- **Grafana auth for v1: local admin, not Keycloak OIDC.** Reasons: the audience is 1-2 operator
  staff on an SSH tunnel; OIDC would need a client in the vendor realm and couples Grafana to Keycloak,
  so a Keycloak outage (an event you open Grafana for) would also lock you out of Grafana. Revisit
  when Grafana is exposed beyond localhost or has more than a few users. Set
  `GF_AUTH_ANONYMOUS_ENABLED=false` and `GF_AUTH_BASIC_ENABLED=true` explicitly.
- Prometheus and Alertmanager UIs: no auth, never exposed; that is the control.
- Alert e-mails carry only alert name, realm, severity and a pointer to the app; never record ids,
  hashes, phone numbers or error text from user data. Today `ops_job_failing` puts `err.Error()` into
  the e-mail params (`jobs/scheduler.go:257`); cap and scrub it with the §1.3 scrubbers.

---

## 10. Chain metrics vs tamper-evidence

### 10.1 Exists

- Per-site hash chain, `FirstChainBreak` / `VerifyChain` (`backend/internal/repository/chain.go:38-96`),
  signed heads by the signer (`docker-compose.app.yml:221-252`), offline `garda-verify`.
- Breaks are visible only to someone who asks: online check response (`handler/chain_verify.go:244-268`),
  proof-pack status (`proofpack/collect.go:278-300`), signer log line `sign due heads`
  (`cmd/signer/main.go:218-220`). The signer comment calls a refused site "an alert, not a dead signer"
  (`cmd/signer/main.go:224-226`), but no alert exists.
- Nothing chain-related is in Prometheus today, so nothing leaks there either.

### 10.2 Rules

Metrics must never encode chain content: no hash or hash prefix, no sequence number, no key id, no
witness or record counts per guard or site, no `site_id`. Prometheus, Alertmanager and e-mail are
outside the app's realm scoping and audit log; anything there is readable by whoever reads the box's
monitoring.

Exposed, and nothing else:

| Metric | Type | Labels |
|---|---|---|
| `sp_chain_verify_runs_total` | counter | realm, source, result |
| `sp_chain_break_detected` | gauge 0/1 | realm |
| `sp_chain_last_verified_timestamp_seconds` | gauge | realm |
| `sp_chain_break_acknowledged` | gauge 0/1 | realm |
| `sp_signer_sign_errors_total` | counter | reason |

Alert text: "Chain break detected in realm `X`. Open GARDA -> Audit to see which site and record."
Details (site, first broken seq, reason) live in the authenticated app, which already scopes by realm
and logs who looked.

### 10.3 Signal lifecycle

New scheduled job `chain_verify` (worker): hourly, per site, verifies from the newest signed head
backwards to the previous one (cost is bounded by the distance between heads, `chain_verify.go:25-28`),
records the result in a `chain_verify_state` row per site (state, first detected at, acknowledged by/at),
and sets the gauges per realm. On a new break it also publishes `ops_chain_break` (in-app, D-027
pipeline).

```mermaid
stateDiagram-v2
    [*] --> Verified
    Verified --> Verified: scheduled verify passes (system)
    Verified --> BreakDetected: verify finds a break (system, or signer refusal)
    BreakDetected --> Acknowledged: platform-admin acknowledges in Audit UI, with a note
    Acknowledged --> Reverified: operator starts a new signer epoch after investigation, next verify passes (system)
    BreakDetected --> Reverified: re-read shows a transient read error, not a break (system)
    Reverified --> Verified: next scheduled verify passes (system)
    Acknowledged --> BreakDetected: a further break in another site of the realm (system)
    note right of BreakDetected: sp_chain_break_detected=1, ChainBreakDetected critical, repeats 1 h
    note right of Acknowledged: gauge stays 1, sp_chain_break_acknowledged=1, alert drops to warning, repeat 24 h
```

Who can move it:

| Transition | Actor | Recorded |
|---|---|---|
| -> BreakDetected, -> Reverified, -> Verified | system (worker job) | `chain_verify_state` |
| -> Acknowledged | `platform-admin` only (vendor); client roles see the state, cannot change it | audit log row with note |
| new epoch | operator on the host (`signer new-epoch`, `cmd/signer/main.go:7,48`) | signer log + `keyring` |

A break is never "fixed" in place; the old segment stays broken and provable. "Resolved" means
explained and a new epoch started, so later records are protected again. ChainBreakDetected uses the
acknowledged gauge to downgrade: `max by (realm) (sp_chain_break_detected) == 1 unless max by (realm) (sp_chain_break_acknowledged) == 1`
for critical, and a warning rule for the acknowledged case.

---

## Implementation order

Each PR is independently useful and keeps CI green. Metric names are added to the runbook §8 contract
in the same PR (D-030).

1. **Telemetry contract + metric hygiene** (backend, small). Backend accepts both beacon shapes (§6.3);
   `sp_device_beacons_total`; replace `sp_device_outbox_pending{device}` with
   `sp_device_outbox_pending_sum{realm}`; test for the unmatched-route label; fix the stale comment
   `main.go:204-206`. DECISIONS entry for the beacon contract.
2. **Logging** (backend + infra). `internal/logx` writer + slog `ReplaceAttr`, shared deny-list with
   `RedactJSON`; field renames (`ts`, `msg`, `request_id`), `realm`, `route`; skip probe 2xx; `ip` only on
   401/403/429; raise api/worker log caps. Test: deny-listed keys never reach stdout.
3. **Integrity signals** (backend + infra). `chain_verify` job + `chain_verify_state` table (reserve a
   migration number), `sp_chain_*`, signer `/metrics` + scrape job, `sp_audit_write_failures_total`,
   `sp_audit_guard_ok`, `ops_chain_break` event, Audit UI acknowledge action (platform-admin),
   ChainBreakDetected / ChainVerifyStale / AuditIntegrityFailure, `integrity.json`.
4. **Alert consolidation + SLOs** (backend + infra). `realm` on the HTTP counter and notification
   metrics, `sp_sos_delivery_seconds`, `sp_notification_send_seconds`, recording rules, 28 -> 16 alerts,
   new inhibit rules and `group_by`, `notifications.json`, `field-ops.json`, Overview realm variable,
   Keycloak/Postgres rows in `host.json`; port-binding CI check; explicit Grafana anonymous off.
5. **Health tri-state + mobile crashes** (backend + mobile + CI). `/health`/`/ready` per §5.3,
   `sp_health_state`; `POST /device/crashes`, `device_crashes` table + retention; app ring buffer,
   upload on reconnect, full stacks; release build with `--obfuscate --split-debug-info`, symbols as
   CI artifact.

## Open questions

Only what the audit could not settle. Each has a default that the PRs above assume.

1. **Do clients ever see Grafana or infra alerts?** Default: no. Operator only; clients see integrity
   and SLA data in the app.
2. **Per-realm alert routing** (separate e-mail per client realm)? Default: no; one
   `ALERT_EMAIL_TO`, realm in the subject; the commented route stays as the pattern.
3. **"Audit log integrity" meaning.** In the repo TAQ-17 is the record chain (`PROGRESS.md:170`), and
   `audit_log` has only an append-only trigger (`migrations/005_be_security.up.sql:32`), no hash chain.
   Default: audit integrity = trigger present + no failed audit writes; a hash chain on `audit_log` is
   a separate feature, not part of this work.
4. **Chain verify cadence.** Default: hourly per site, from the newest signed head; revisit if
   `sp_job_runs_total{job="chain_verify"}` run time exceeds 5 min.
5. **Where symbolication happens.** Default: vendor side with CI-archived symbols, not on the customer
   box.
6. **Client IP in logs (UU PDP).** Default: `ip` only on 401/403/429 lines; 14-day log target.
7. **SLO targets.** Default: API availability 99.5 % over 30 days; SOS delivery 99 % of sends within
   60 s over 30 days.
8. **TenancyDataInconsistent**: keep in Alertmanager or move to an ops event? Default: move to
   `ops_tenancy_inconsistent`.
9. **Beacon fix side.** Default: backend accepts both shapes for one release, then the app sends the
   documented shape; no forced tablet update.
