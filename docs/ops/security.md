# Security settings, audit log and limits (BE-S*)

| Variable | Default | Meaning |
|---|---|---|
| `KEYCLOAK_WEB_CLIENT` | `securepatrol-web` | Web roles (admin, supervisor, hr, client-readonly, platform-admin) only count in tokens of this client (fixed: `docker-compose.app.yml` does not pass it) |
| `KEYCLOAK_TABLET_CLIENT` | `securepatrol-tablet` | The `device` role only counts in tokens of this client (fixed: `docker-compose.app.yml` does not pass it) |
| `PLATFORM_ADMIN_REALMS` | *(empty = any)* | Realms whose `platform-admin` users manage channels, ops alerts and backups ([Keycloak](keycloak.md#the-operator-role-platform-admin)) |
| `TRUSTED_PROXIES` | `docker-compose.app.yml` passes `SP_DOCKER_SUBNET` (172.28.0.0/24) unless `.env` sets it; backend default without either: `10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,127.0.0.1/32,::1/128` | Peers whose `X-Real-IP` header is believed (nginx); `X-Forwarded-For` is ignored |
| `WHATSAPP_API_URL_ALLOWLIST` | `https://graph.facebook.com/` | Allowed WhatsApp API URL prefixes (comma-separated) |
| `SMTP_ALLOWED_PRIVATE_NETS` | *(empty)* | Private IPs/CIDRs an SMTP host entered in the UI may resolve to |
| `RATE_LIMIT_USER_WRITES_PER_MIN` | `120` | Writes per web user per minute (0 = off) |
| `RATE_LIMIT_DEVICE_WRITES_PER_MIN` | `600` | Writes per tablet per minute — high enough for an offline backlog |
| `RATE_LIMIT_SOS_PER_MIN` | `5` | New SOS alerts per tablet per minute (retries are never limited) |
| `RATE_LIMIT_AUTH_FAILURES_PER_MIN` | `30` | Failed logins/invalid tokens per client IP before 429 |
| `RATE_LIMIT_GUARD_SESSIONS_PER_MIN` | `20` | Server PIN checks (`POST /device/guard-sessions`) per tablet per minute |
| `GUARD_TOKEN_SECRET` | *(derived)* | HS256 key of guard tokens, ≥ 32 bytes. Unset = derived from `SETTINGS_ENCRYPTION_KEY` (HKDF). Changing it ends all guard sessions (guards unlock again online) |
| `GUARD_SESSION_TTL` | `12h` | Lifetime of a guard token (5m–168h); the tablet re-verifies the PIN after it |
| `GUARD_TOKEN_GRACE` | `168h` | How long after expiry a token still proves records made before its expiry (offline queue; = the 7-day sync window) |
| `QR_SIGNING_SECRET` | *(derived)* | HMAC key of checkpoint QR codes, ≥ 32 bytes. Unset = derived from `SETTINGS_ENCRYPTION_KEY`. **Changing it invalidates every printed signed QR code** (regenerate + reprint) |

nginx must pass the client address as `X-Real-IP $remote_addr` (it does in
`infra/nginx`, [Component notes](components.md)); otherwise audit IPs and per-IP limits see nginx's address.
Rate limits are kept in Redis and are skipped (logged) while Redis is down.

**Audit log.** Every write request is recorded in `audit_log` (who, realm,
roles, route, resource, client IP, status; a redacted copy of the body for
admin/supervisor/HR changes; before/after for attendance overrides and guard,
site, route, device, shift and template changes). Admins read their realm's
entries in the web app or via `GET /api/v1/audit`. The table is append-only — a
database trigger rejects UPDATE, DELETE and TRUNCATE for every role ([First install](install.md#database-roles-inf-s4)). Retention:
keep it; if it must be pruned, do it as a DBA (`POSTGRES_USER`) with the trigger
temporarily disabled and record that in the change log.

**Uploads.** Photo metadata (EXIF/GPS) is removed before storage and photos
cannot be replaced once uploaded (the photos bucket is also versioned).

## Data retention and personal data (BE-S9, UU PDP 27/2022)

The worker's `retention` job runs hourly (in batches; a backlog drains over
several runs) and applies these periods (days; `0` = keep), set in `.env`:

| Data | Variable | Default | What happens |
|---|---|---|---|
| Visitor logs + visitor photos | `RETENTION_VISITOR_DAYS` | 365 | row and photo deleted |
| Clock-in selfies | `RETENTION_SELFIE_DAYS` | 365 | photo deleted, reference cleared (attendance kept) |
| Attendance and checkpoint-scan GPS | `RETENTION_GPS_DAYS` | 365 | coordinates cleared |
| Notification contents | `RETENTION_NOTIFICATION_DAYS` | 180 | subject, body, recipient, dedupe key cleared (the row stays for statistics) |
| Incident / defect / checkpoint photos | `RETENTION_EVIDENCE_PHOTO_DAYS` | 0 (keep) | photo deleted, reference cleared — evidence: set only on legal advice |

Photos are deleted **with every version** (the photos bucket is versioned), so
the app's MinIO user needs `s3:DeleteObject`, `s3:DeleteObjectVersion` and
`s3:ListBucketVersions` on the photos bucket only (`minio-init.sh`; re-run with
`docker compose up -d minio-init` after upgrading). Failures are retried next
run; watch `sp_retention_items_total{result="failed"}` and the `retention` job
in `sp_job_runs_total`. Off-site restic snapshots keep deleted data until they
expire (30 daily + 12 monthly). `audit_log` is append-only and not purged in v1.
Backups (`BACKUP_RETENTION_DAYS`) are handled by the bucket lifecycle.

Visitor ID card numbers are encrypted at rest (AES-256-GCM, key derived from
`SETTINGS_ENCRYPTION_KEY` with HKDF, info `securepatrol pii v1`) and shown masked
(`3201********0001`) except on the visitor detail for admins/supervisors. Rows
stored before this change are encrypted by the retention job. **Changing
`SETTINGS_ENCRYPTION_KEY` makes stored ID numbers unreadable** (shown as
`[unreadable]`) — keep the key in the config backup.

## Tablet health

Tablets send a health beacon (`POST /device/telemetry`, ≤ 1/min) — app version,
outbox backlog, SOS pending, clock offset, recent errors. The web *Devices* page
shows the latest one; Prometheus gets `sp_device_outbox_pending_sum{realm}` (backlog of the
realm's active tablets, from the worker's 5-minute `device_health` job) and `sp_device_beacons_total{realm}` from the API; per-tablet detail is
on the *Devices* page, not in Prometheus. Each beacon logs one `device beacon` info line (counts only). Until the fleet runs an app
that sends the documented shape (D-144), legacy fields are accepted and counted in
`sp_device_beacon_legacy_fields_total{field}`; the API logs one WARN per field per process. A tablet whose beacon is old or whose outbox keeps growing is offline or
stuck (see [Tablets](tablets.md)).
