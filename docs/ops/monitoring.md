# Monitoring (INF-M1/M2, BE-O1)

Grafana `http://127.0.0.1:3001`, Prometheus `:9090`, Alertmanager `:9093` — bound to
localhost; use `ssh -L 3001:127.0.0.1:3001 -L 9090:127.0.0.1:9090 server`.
Dashboards (folder *GARDA*, provisioned from `infra/grafana/dashboards`, edit
by exporting JSON and committing): **Overview** (SOS, worker heartbeat, notifications,
API), **Jobs, backups, certificates**, **Host & containers**.

Health and metrics endpoints of the app:

| Endpoint | Where | Meaning |
|---|---|---|
| `GET /health` | API `:8080` (also via nginx) | DB + Redis reachable |
| `GET /ready` | API `:8080` (also via nginx, status only) | DB, Redis and MinIO reachable (503 otherwise) |
| `GET /metrics` | API `:8080`, internal only | Prometheus: HTTP metrics + Go/process |
| `GET /health` | worker `WORKER_HTTP_ADDR` (`:9091`), internal only | 200 only if the notification dispatcher and the scheduler ticked within 60 s (container healthcheck) |
| `GET /metrics` | worker `:9091`, internal only | Prometheus: notification, job and backup metrics |
| `GET /auth/health/ready` (`/live`, `/started`) | Keycloak management port `:9000`, internal only | Keycloak serves requests (database reachable, start-up/migration done); container healthcheck |
| `GET /auth/metrics` | Keycloak `:9000`, internal only | Prometheus: JVM, HTTP, database pool, cache metrics |

Keycloak 26 serves health and metrics only on its management port 9000, which is not
published on the host and not proxied; its main port 8080 answers 404 for both. nginx
answers 404 for `/metrics`, `/api/metrics`, `/auth/metrics` and `/auth/health` anyway,
so metrics are never reachable from outside. By hand:
`docker compose exec keycloak sh -c 'exec 3<>/dev/tcp/127.0.0.1/9000 && printf "GET /auth/health/ready HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n" >&3 && cat <&3'`.

Scraped: api `:8080/metrics`, worker `:9091/metrics`, Keycloak `:9000/auth/metrics`, MinIO, node-exporter
(host, incl. the off-site textfile metrics), cAdvisor (containers), postgres/redis
exporters, blackbox probes of `https://SERVER_HOST` and `:9443` (TLS chain + expiry).
Alert rules: `infra/prometheus/alerts.yml` (what each alert means and what to do:
[alerts.md](../alerts.md)); e-mail via `ALERT_EMAIL_TO` + `ALERT_SMTP_*`
(empty = alerts only in the UI). Critical alerts repeat hourly until resolved.

SLOs (group `securepatrol-slo`, error budget on the Overview dashboard): API 99.5 % of
requests without 5xx over 30 days (probes `/health`, `/ready`, `/metrics` excluded) and
SOS 99 % of deliveries sent within 60 s over 30 days. `APIAvailabilityBurnRate` and
`SOSDeliveryBurnRate` fire as critical when the budget burns 14.4x too fast (1 h and 5 m)
and as warning at 6x (6 h and 30 m). Rule tests: `promtool test rules prometheus/alerts_test.yml`.

Metric contract with the backend (alert rules and dashboards depend on it):

- API: `sp_http_requests_total{method,route,status}`,
  `sp_http_request_duration_seconds{method,route}` (route = route pattern),
  `sp_audit_write_failures_total` (audit_log rows that could not be written; the request still succeeded),
  `sp_tenancy_errors` (client company data that does not fit the realm settings, [Client companies](client-companies.md)),
  `sp_device_beacons_total{realm}` (realm = the device's realm),
  `sp_device_beacon_legacy_fields_total{field=sos_pending|outbox_paused|pin_failures|errors}` (D-144).
- Worker: `sp_device_outbox_pending_sum{realm}` (`device_health` job, every 5 min, D-162),
  `sp_notifications_total{channel,event,result=sent|retry|failed}`,
  `sp_notification_queue_depth{lane=sos|normal}`, `sp_notifications_failed_total{event}`,
  `sp_sos_unacknowledged`, `sp_sos_delivery_seconds{channel}` (SOS raised -> delivery sent),
  `sp_worker_heartbeat_timestamp_seconds`,
  `sp_job_runs_total{job,result=success|error|skipped}`,
  `sp_job_last_success_timestamp_seconds{job}`,
  `sp_backup_last_success_timestamp_seconds` (0 = no successful backup yet),
  `sp_push_sent_total{kind=webpush|fcm,event,result=sent|retry|failed|gone}`
  (push is not counted in `sp_notifications_total`; the API exports it for test pushes),
  `sp_chain_verify_runs_total{realm,source=scheduled|online|proofpack,result=valid|unproven|broken|error}`
  (only `scheduled` is counted so far), `sp_chain_break_detected{realm}` (1 = the last hourly
  `chain_verify` found a break in a site of the realm; which site and record is in the app's
  Audit page, never in metrics or logs), `sp_chain_last_verified_timestamp_seconds{realm}`
  (last run in which every site of the realm verified).
- Off-site job (node-exporter textfile): `sp_offsite_backup_last_result`,
  `sp_offsite_backup_last_success_timestamp_seconds`, `sp_offsite_check_last_result`,
  `sp_offsite_check_last_success_timestamp_seconds`.
- Both app processes: Go and process collectors (`go_*`, `process_*`).

Failure results are matched as `result=~"error|fail.*"`. The backend label `job`
collides with Prometheus' target label and appears as **`exported_job`** in queries.

Worker and API tuning (`.env`; backend defaults in brackets, listed commented out in
`.env.example`, uncomment to override, D-152): `DB_MAX_CONNS` [20, per process],
`DB_STATEMENT_TIMEOUT` [30s], `NOTIFY_WORKERS` [4, min 2], `BACKUP_HOUR` [2],
`BACKUP_TZ` [Asia/Jakarta], `BACKUP_TIMEOUT` [1h]. Fixed in `docker-compose.app.yml`:
`WORKER_HTTP_ADDR` [:9091 — healthcheck and Prometheus use it],
`WORKER_SHUTDOWN_TIMEOUT` [40s; the worker container has `stop_grace_period: 60s`],
`BACKUP_KEYCLOAK_DATABASE_URL` ([Backups](backups.md)).

Logs: every 5xx is logged with its `request_id` (also returned to the client);
notification deliveries log the `request_id` of the API call that caused them.
Docker logs (json-file) are capped per container, so they cannot fill the disk: api and
notification-worker at 10 × 50 MB (`x-logging-app`, about 16 days at one realm's volume,
D-146), every other service at 5 × 10 MB (`x-logging`); `DiskAlmostFull` fires at 85 %.
