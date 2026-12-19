# Decisions Log

Append-only. To change a decision, add a new entry that supersedes the old one
and mark the old one `Superseded by D-xxx`. Product-level questions also appear
in PRD §9 (OQ-x). New entries go at the bottom with the next free number
(currently 157). D-054 to D-057, D-111 and D-123 were cited before their entries
existed; the entries for them at the bottom are backfilled from what the repo shows.
Number 139 was never used. CI (`infra/scripts/check-doc-refs.py`) fails on a cited D-number
without an entry here.

---

### D-001 — Shared tablets: device token + local PIN (PRD OQ-9)
- **Date:** 2026-10-07 · **Status:** Accepted
- Each tablet is a Keycloak user with realm role `device`, logging in through the
  public client `securepatrol-tablet` (password grant + offline token).
- The tablet calls `POST /device/register`; it stays `pending` until an admin
  approves it and assigns exactly one site. Admin can revoke at any time.
- Guards unlock the tablet with a 4–6 digit PIN verified **locally** against a
  bcrypt hash from `GET /device/roster`, so switching guards works offline.
- Every tablet request sends the device token plus `X-Guard-ID`; the API checks
  the guard is active and assigned to the device's site.
- Trade-off: PIN hashes on the device are brute-forceable offline (short PINs).
  Mitigation: bcrypt cost, encrypted on-device storage, device revocation.

### D-002 — UI languages: English + Bahasa Indonesia (PRD OQ-7)
- **Date:** 2026-10-07 · **Status:** Accepted. Thai dropped. Notification language per site (`config_json.language`, default `id`).

### D-003 — Recurring shifts = templates + pre-generated shifts (PRD OQ-8)
- **Date:** 2026-10-07 · **Status:** Accepted
- `shift_templates` (guard, site, local start/end time, ISO weekdays, validity).
  End ≤ start means the shift ends the next day.
- The worker generates concrete `shifts` 14 days ahead (idempotent via unique
  `(template_id, start_time)`). Editing a template deletes its future shifts
  without attendance and regenerates. Editing a single shift detaches it from
  its template. One-off shifts have no template.
- `shifts.repeat_rule` was dropped (migration 003).

### D-004 — Attendance model
- **Date:** 2026-10-07 · **Status:** Accepted
- One attendance record per shift (unique `shift_id`); clock-in requires a shift
  whose window `[start − clock_window, end)` contains the clock-in time.
- `status` = arrival outcome: `present | late | absent`. Lateness and early
  departure are stored as `late_minutes` / `early_out_minutes`, so "late and
  left early" keeps both labels. A shift without a record reports `pending`.
- Per-site settings in `sites.config_json`: `clock_window_minutes` (15),
  `late_grace_minutes` (5), `early_out_grace_minutes` (5), `absent_after_minutes`
  (30), `idle_lock_minutes` (5), `language` (`id`).
- Admin override upserts the record of a shift with a mandatory reason (audited).

### D-005 — Multi-tenancy via Keycloak realms
- **Date:** 2026-10-07 · **Status:** Accepted
- `KEYCLOAK_REALMS` lists trusted realms; issuer = `KEYCLOAK_PUBLIC_URL/realms/<r>`,
  keys from `KEYCLOAK_URL/realms/<r>/…/certs`. Only tokens with `azp` in
  `KEYCLOAK_ALLOWED_CLIENTS` are accepted.
- Sites belong to a realm (`sites.keycloak_realm`, set from the creator's token).
  All site-scoped data is visible only to principals of that realm.
- Install-wide settings (notification channels, backups) are editable by an
  `admin` of any realm — admins are security-company staff, not clients.

### D-006 — Offline sync is idempotent
- **Date:** 2026-10-07 · **Status:** Accepted
- Tablet create endpoints accept a client UUID `id`; repeats return the existing
  row (200) instead of creating duplicates (critical for SOS retries every 10 s).
- Client event timestamps (`clock_in_at`, `scanned_at`, `fired_at`, `occurred_at`)
  are accepted if within [now − 7 days, now + 2 min]; otherwise 400.

### D-007 — Attendance sync conflicts go to a review queue
- **Date:** 2026-10-07 · **Status:** Accepted
- If an offline clock-in arrives after the shift was auto-flagged absent, the
  record is converted to the clock-in and flagged `needs_review`. Supervisors
  clear it via the review queue (PRD FR-OFF-02).

### D-008 — Patrol sessions and SLA
- **Date:** 2026-10-07 · **Status:** Accepted
- A patrol is a `patrol_session` (route, guard, start/end). Scans belong to a session.
- SLA per checkpoint (`sla_minutes`, nullable). Due time = scan time of the
  previous checkpoint in route order (session start for the first; if the previous
  was missed, its due time). Breaches are stored once per (session, checkpoint)
  in `sla_breaches`; the worker checks every 30 s and notifies on first insert.
- Sessions left open for 12 h are auto-abandoned.

### D-009 — Incidents are immutable; corrections are amendments
- **Date:** 2026-10-07 · **Status:** Accepted
- Original incident fields never change. Supervisors/admins add
  `incident_amendments` (changes JSON + mandatory reason). Status workflow
  (open → in_progress → resolved) is not an amendment.

### D-010 — Notifications pipeline
- **Date:** 2026-10-07 · **Status:** Accepted
- Per-site `notification_rules` (event × channel × recipient).
  Events: `sos`, `sla_missed`, `absent`, `late_clock_in`, `incident_high`,
  `defect_opened`, `monthly_recap`.
- `notification_log` (Postgres) is the source of truth, one row per recipient,
  with an optional `dedupe_key`; Redis only carries row IDs (queue + delayed-retry
  ZSET). Max 3 attempts, then `failed`; admin can retry from the UI.
- Channels implement a small interface so LINE/Telegram can be added in v2.
- WhatsApp Cloud API only allows business-initiated messages through **approved
  templates**: configure a template with one body parameter; free-form text is
  only a fallback.

### D-011 — Channel secrets stored encrypted
- **Date:** 2026-10-07 · **Status:** Accepted
- Admin edits SMTP/WhatsApp settings in the web UI (PRD FR-NOT-02). Stored in
  `system_settings`, secrets AES-GCM encrypted with `SETTINGS_ENCRYPTION_KEY`;
  env vars act as defaults. Secrets are never returned (masked).

### D-012 — Media storage
- **Date:** 2026-10-07 · **Status:** Accepted
- Object keys: `sites/<site_id>/<kind>/<uuid>.<ext>`; tablets may reference a key
  before uploading it (offline) — readers show such photos as pending.
- Uploads go through the API (`POST /media`, images ≤ 10 MB). Reads use pre-signed
  URLs on `MINIO_PUBLIC_ENDPOINT`.

### D-013 — Times and time zones
- **Date:** 2026-10-07 · **Status:** Accepted
- All timestamps UTC. Day/month boundaries computed in the site's IANA zone in Go;
  the binary embeds `time/tzdata`. Night shifts belong to the day they start.

### D-014 — Live patrol view: polling first
- **Date:** 2026-10-07 · **Status:** Accepted (temporary)
- v1 web polls `GET /patrol/live` every 10 s. WebSocket (PRD §6) and a map view
  (needs checkpoint coordinates, now optional `lat/lng` on checkpoints) are follow-ups.

### D-015 — Backups
- **Date:** 2026-10-07 · **Status:** Accepted
- Worker runs `pg_dump -Fc` daily at `BACKUP_HOUR` and on demand from the web UI,
  streaming into the versioned MinIO backups bucket. Runtime image is Alpine with
  `postgresql16-client` (replaces distroless). Restore steps in `docs/runbook.md`.

### D-016 — Backend code structure
- **Date:** 2026-10-07 · **Status:** Accepted
- `handler.Handler` struct holds dependencies; repository functions take `DBTX`
  and return `ErrNotFound`; see CLAUDE.md conventions.

### D-017 — Mobile app deferred
- **Date:** 2026-10-07 · **Status:** Superseded by D-024
- Focus on backend, web and infra for v1. The Flutter app will be updated later to
  the device-token/PIN flow (D-001) and the new endpoints.

### D-018 — Guards always belong to a site
- **Date:** 2026-10-07 · **Status:** Accepted
- `site_id` is mandatory when creating/updating a guard. The guards table has no
  realm column; the site is what scopes a guard to a client realm, so unassigned
  guards would leak across realms.

### D-019 — Deployment topology details
- **Date:** 2026-10-07 · **Status:** Accepted
- Keycloak uses its own database (`keycloak`) in the same Postgres server, created
  by `infra/postgres/init`. Keycloak runs in production mode (`start`) under
  `/auth` behind nginx; `KEYCLOAK_PUBLIC_URL` is both Keycloak's hostname URL and
  the token issuer prefix the API trusts.
- Browsers fetch photos through nginx on port **9443** (TLS) which proxies to MinIO
  preserving the Host header, so pre-signed URLs stay valid
  (`MINIO_PUBLIC_ENDPOINT=<host>:9443`). MinIO's own ports are bound to localhost.
- Web container gets runtime config (`/config.js`) from env vars; images are
  environment-independent.
- The API runs DB migrations on start; the worker waits for a healthy API.

### D-020 — Supervisor read access in the web app
- **Date:** 2026-10-08 · **Status:** Accepted (confirmed by product owner)
- Supervisors see Schedules, Guards and Patrol routes (incl. QR printing)
  read-only, matching what the API allows them to read. Only admins edit.
  Role → page mapping lives in `web/src/lib/roles.ts`.

### D-021 — CI/CD
- **Date:** 2026-10-08 · **Status:** Accepted
- Production deploys run only from a version tag (`v*`) or a manual
  `workflow_dispatch` with a branch/tag — never on every push. The server
  checks out that ref and runs the compose stack from `infra/` with
  `--wait`, so an unhealthy service fails the deploy. Mail notification
  is sent only when the SMTP secrets are configured.
- `gosec` is pinned to v2.20.0 (newer versions need Go ≥ 1.25; the repo
  targets Go 1.22).
- Mobile CI is manual-only while the app is deferred (D-017).

### D-022 — Web UX: design system, setup guide, demo mode
- **Date:** 2026-10-09 · **Status:** Accepted
- Product owner found the first web version confusing. The web app now has a
  documented design system (`web/DESIGN.md`): Inter (self-hosted for
  on-prem), slate neutrals, brand blue, dark navy shell, shared UI kit.
- Information architecture: grouped navigation (Today · Operations · People ·
  Insights · Administration); a location picker in the top bar.
- "Where do I start?" is answered by a **setup guide** (`/setup`) whose six
  steps (location → guards & PINs → schedule → routes & QR → tablet → alerts)
  complete themselves from live data, a first-run welcome screen, and a
  progress card in the sidebar/dashboard. Pages open their create form from
  `?new=1` deep links.
- The dashboard is "Today": needs-attention list first, then KPIs, live
  patrols, guards on duty, recent incidents.
- **Demo mode** (`npm run dev:demo`, or `DEMO=true` on the web container):
  sample data answered in the browser by `src/demo/mockApi.ts`, role switcher,
  empty-workspace mode. Used for design review, training and client demos; the
  mock must be kept in sync with docs/api.md. It is a lazily loaded chunk and
  never active unless configured.

### D-023 — WhatsApp recipients stored in international format
- **Date:** 2026-10-09 · **Status:** Accepted
- Numbers entered as Indonesian local format (`08…`) are stored as `628…`
  (API and web both normalise); WhatsApp requires the country code.

### D-024 — Mobile tablet app un-deferred (supersedes D-017)
- **Date:** 2026-10-09 · **Status:** Accepted
- Flutter 3.24 app for the shared post tablet, built against docs/api.md:
  first-run server setup (URL + organisation realm), device login with the
  Keycloak device account (password grant, offline token kept in secure
  storage), registration → wait for approval, roster sync, guard picker +
  local bcrypt PIN unlock, auto-lock after the site's idle time.
- Every field action goes through a persistent SQLite **outbox** with client
  UUIDs and event timestamps (idempotent replays, D-006); photos are saved
  locally and uploaded first with deterministic keys
  `sites/<site>/<kind>/<uuid>.jpg`. SOS jumps the queue and retries every 10 s.
- State management: `provider`; config via first-run screen with
  `--dart-define` defaults (no bundled .env asset).
- Two tablet endpoints added to the API: `GET /device/status` (acting guard's
  current shift, open attendance and running patrol) and `GET /device/sos`
  (unacknowledged SOS of the site, so supervisors on any tablet see them).

### D-025 — Ops alerts are platform-admin only
- **Date:** 2026-10-12 · **Status:** Accepted
- The install-wide operations alerts (`/notifications/ops-event-types`,
  `/notifications/ops-rules`, `/notifications/ops-log`, from the reliability
  work) need the `platform-admin` role, like the channel settings and backups
  (security work, BE-S3). They cover every tenant, so a realm `admin` must not
  read or receive them. Per-realm notification rules and logs stay `admin`.

### D-026 — Notification outbox and dispatch (amends D-010)
- **Date:** 2026-10-12 · **Status:** Accepted (audit BE-R1/R2/R5)
- Deliveries (`notification_log`) are written in the same transaction as the
  SOS/incident/defect/clock-in that caused them; a replay re-stages missing
  deliveries (24 h, same site). Workers claim due rows from Postgres
  (`FOR UPDATE SKIP LOCKED` + lease); Redis `notifications:wake` only wakes them.
- `NOTIFY_WORKERS` senders (default 4); one serves only SOS. Every send has a
  timeout (SMTP dial + deadline). SOS retries 10/20/30 s then every 60 s for
  30 min; other events 30 s, 2, 10, 30 min. A manual retry = one attempt.

### D-027 — Install-wide ops alerts
- **Date:** 2026-10-12 · **Status:** Accepted
- `ops_alert_rules` (no site) for `ops_backup_failed`, `ops_backup_stale`
  (> 26 h), `ops_sos_undelivered` (SOS delivery gave up or site has no SOS
  rule) and `ops_job_failing`. Platform-admin only (D-025). Platform alerts
  (worker down, disk, certs, SOS unacknowledged) come from Alertmanager.

### D-028 — SLA evaluation (amends D-008)
- **Date:** 2026-10-12 · **Status:** Accepted (audit F2)
- Ended sessions (incl. abandoned/early-ended) are evaluated once
  (`sla_checked_at`): late and missed checkpoints are breaches. A running
  session breaches only when a later scan arrived or the tablet has been online
  (`devices.online_since`) across the due time (1 min grace), so offline
  patrols synced later produce no false alerts.

### D-029 — Backups and DR (amends D-015)
- **Date:** 2026-10-12 · **Status:** Accepted (audit BE-R3, INF-B*)
- RPO 24 h / RTO 4 h. Daily `pg_dump` of the app DB **and** Keycloak DB at
  `BACKUP_HOUR` in `BACKUP_TZ` (Asia/Jakarta), `BACKUP_TIMEOUT` per dump,
  password via `PGPASSWORD`, serialised by an advisory lock; failures/staleness
  raise ops alerts. Nightly encrypted restic copy (backups + photos + config
  bundle) to `OFFSITE_BACKUP_REPO` on another disk/NAS, 30 daily + 12 monthly,
  monthly `restic check`. Pre-deploy dumps. Quarterly restore drill (runbook §5).

### D-030 — Observability contract
- **Date:** 2026-10-12 · **Status:** Accepted (audit BE-O1, INF-M1/M2)
- Metric names `sp_*` are a contract (runbook §8). API `/metrics` is never
  proxied publicly; `/health` and `/ready` are. Worker `/health` + `/metrics` on
  `:9091`; health requires dispatcher + scheduler ticks < 60 s. 5xx bodies carry
  `request_id`. Prometheus + Alertmanager (e-mail) + provisioned Grafana, bound
  to localhost (`docker-compose.ops.yml`).

### D-031 — Toolchain policy (supersedes the gosec pin in D-021)
- **Date:** 2026-10-12 · **Status:** Accepted (audit BE-S7)
- Backend targets the oldest *supported* Go release (now 1.26); CI reads it
  from `go.mod`. golangci-lint v2, gosec 2.29, govulncheck (fails on reachable
  vulns), Trivy image scans, `npm audit --audit-level=high`, Dependabot. All
  GitHub Actions pinned by commit SHA.

### D-032 — platform-admin and token binding
- **Date:** 2026-10-12 · **Status:** Accepted (audit BE-S3/S6; user decision)
- Install-wide settings (channels, backups, ops alerts) need realm role
  `platform-admin` (optionally limited by `PLATFORM_ADMIN_REALMS`) — held only
  by the operator. Realm `admin` administers its own realm only.
- Only access tokens (`typ: Bearer`) are accepted; web roles count only from
  the web client, `device` only from the tablet client.
- Changing a channel's destination requires re-entering its secret; WhatsApp
  URLs allow-listed; SMTP hosts must be public or allow-listed (checked again at
  connect time).

### D-033 — Data integrity and evidence
- **Date:** 2026-10-12 · **Status:** Accepted (audit BE-S1/S2/S4/S8/S9)
- Idempotent replays return a record only to the same site/session/guard,
  otherwise 409 `id_conflict`.
- Photos are write-once (identical retry 200, otherwise 409 `media_exists`),
  metadata (EXIF/GPS) stripped server-side, photos bucket versioned; photo
  access depends on kind and role.
- `audit_log` is append-only (trigger), written synchronously with a redacted
  body summary and before/after for key changes; `GET /audit`. Client IP from
  `X-Real-IP` of trusted proxies only.
- `received_at` + `flags` (`late_sync`, `clock_ahead`, `backdated_on_time`,
  `gps_far`, `too_fast`) on attendance/scans/incidents/SOS; suspicious
  clock-ins go to the review queue.
- Limits: 64 KB JSON bodies, field length limits, Redis rate limits (fail open).

### D-034 — Deployment model
- **Date:** 2026-10-12 · **Status:** Accepted (audit INF-*)
- One `SERVER_HOST` drives every URL, the cert SAN and realm redirect URIs;
  `make preflight` enforces consistency and strong secrets. Private,
  name-constrained CA by default (install the CA on tablets/PCs).
- Object storage = Silo (maintained MinIO fork) pinned by digest — the
  community `minio/minio` images are gone.
- Staff OTP is enforced by `keycloak-config.sh` (`mfa-required` composite role
  + `browser-mfa` flow), not by realm import. `/auth/admin` and the master realm
  only from `ADMIN_ALLOW_CIDRS`.
- Least privilege: separate DB roles, restricted MinIO users, hardened
  containers, log rotation.
- CD: images built once in CI and pushed to GHCR, deploy gated on green CI for
  the tag, `production` approval, SSH host-key pinning, pre-deploy dumps, keep
  3 image versions. `COMPOSE_FILE` lists infra/app/ops so plain
  `docker compose up -d` works.

### D-035 — Product decisions from the 2026-10 audit (user, 2026-10-12)
- **Date:** 2026-10-12 · **Status:** Accepted
- **Guard identity — both:** when online, unlocking verifies the PIN on the
  server and yields a short-lived signed guard token sent with every request;
  offline work stays possible but is flagged `guard_unverified` for review.
  Checkpoint QR codes are signed (HMAC) and verified by the server.
- **Patrol schedules:** routes get schedules; a "patrol not started" alert
  fires when a scheduled patrol is late; reports show schedule compliance.
- **Client scoping per site:** a user's allowed sites (Keycloak user attribute,
  managed from the web user-management page); empty = whole realm.
- **Incident notifications:** new event `incident_filed` (every incident) next
  to `incident_high`; admins choose per site via rules.
- **Amendments:** stay direct (supervisor/admin, reason required); reports and
  exports show the effective (amended) values.
- **Live map:** site floor plan (uploaded image) with checkpoints placed on it —
  fully on-prem; no online map tiles.
- **Clock window:** keep current behaviour (clock-in from start − window until
  shift end, late after start; clock-out until end + window). The PRD follows.

### D-036 — Guard sessions (implements D-035 "both")
- **Date:** 2026-10-12 · **Status:** Accepted
- `POST /device/guard-sessions` checks the PIN on the server and returns a
  12 h HS256 guard token bound to guard, device and site (`X-Guard-Token`).
  5 wrong PINs lock the guard for 15 min, counted server-side across tablets;
  every attempt is audited. Verification is by event time with a 7-day grace
  for queued records; a bad token is 403 `guard_token_invalid` (never for SOS).
  Records without proof are flagged `guard_unverified`; such clock-ins go to
  review. Offline unlock with the local bcrypt PIN stays possible.

### D-037 — Signed checkpoint QR codes
- **Date:** 2026-10-12 · **Status:** Accepted
- `SP1:<checkpoint_id>:<sig>` (HMAC, version stored in the checkpoint JSON).
  Tablets never receive payloads. Custom codes remain legacy (`qr_unsigned`);
  bad/outdated signatures are accepted but flagged `qr_invalid`.
  `POST /patrol/routes/:id/regenerate-qr` = reprint; rotating
  `QR_SIGNING_SECRET` invalidates every printed code.

### D-038 — Patrol schedules
- **Date:** 2026-10-12 · **Status:** Accepted
- Schedule windows per route (weekdays, start/end, every N minutes, grace);
  expectations materialised 48 h ahead; matched by session event time, one
  session per expected patrol, late starts recorded within 12 h. Missed patrols
  raise `patrol_not_started` even when the tablet is offline. Compliance = on
  time / decided (`GET /reports/patrol-compliance`, KPI, monthly recap).

### D-039 — Tablet app hardening (audit MOB-2..MOB-11)
- **Date:** 2026-10-12 · **Status:** Accepted
- App id `id.co.securepatrol.tablet` (installs as a new app: drain the old
  app's outbox, then uninstall it). Release builds only with the release key
  (`android/key.properties` from CI secrets); never debug-signed by accident.
- Local data: field-level AES-256-GCM (key in secure storage) for every cached
  value and outbox body/token — chosen over SQLCipher (no native build to verify
  here); `allowBackup=false`, data-extraction rules exclude everything.
- TLS: system CAs only; a private CA is bundled into the APK as a Flutter asset
  (`SECUREPATROL_CA_PEM` secret in CI), because Dart's TLS ignores the Android
  network-security config. `http://` servers refused outside debug builds.
- Protected actions: device sign-out, server change and discarding outbox items
  need a supervisor PIN or the device account password, and are refused while
  items are queued. SOS works from the lock screen without a PIN (flagged
  `guard_unverified`). Unlock is refused after 7 days without a roster sync.
- Outbox: priority then local sequence; server-time offset applied to event
  times; poison items parked after 50 attempts / 3 days; replayed "already
  done" answers count as sent; device-level 403s pause the queue; 429 honours
  Retry-After.
- Health beacon every 15 min to `POST /device/telemetry` (backend endpoint to
  be added); crashes kept in a local ring buffer.

### D-040 — Web hardening conventions (audit WEB-*)
- **Date:** 2026-10-12 · **Status:** Accepted
- Settings split: Channels, Backups, Ops alerts and Ops log are visible to
  `platform-admin` only; realm admins see an explanation.
- App idle logout after `IDLE_LOGOUT_MINUTES` (default 30, 0 = off) of no
  keyboard/pointer input; polling never counts as activity.
- SOS banner covers every site the user may see (`GET /sos/active`, falling
  back to per-site polling), with sound, title flash and optional desktop
  notifications.
- Demo mode refuses to start when the runtime config points at a real API or
  Keycloak unless `DEMO_FORCE=true`.
- Tests: Vitest unit tests + Playwright smoke with axe (serious/critical fail)
  in demo mode for every role at 1280 px and 390 px; the e2e server sends the
  production CSP, so CSP violations fail CI.

### D-041 — User and device-account management via Keycloak Admin REST (F1, NFR-09)
- **Date:** 2026-10-12 · **Status:** Accepted
- Per realm a confidential client `securepatrol-admin-api` (service account with
  only `view-users`, `query-users`, `manage-users`, `view-realm`), created by
  `keycloak-config.sh`; secrets in `infra/secrets/keycloak-admin-clients`
  (compose secret, re-read by the API).
- `/users` and `/device-accounts` (admin, own realm): assignable roles admin,
  supervisor, hr, client-readonly; `platform-admin` only by a platform-admin;
  no self-lockout; site-scoped admins confined to their sites. Temporary
  passwords shown once, never audited. Tablet accounts `device-<slug>` with only
  the `device` role and an `@device.invalid` e-mail (Keycloak 24 profile).

### D-042 — Site scoping by token claim `sites` (F4, implements D-035)
- **Date:** 2026-10-12 · **Status:** Accepted
- User attribute `sites` → access-token claim via a mapper on the web client.
  Non-empty claim limits `siteFor` and every realm-wide list; other sites answer
  404. Empty/missing = whole realm; a claim with only invalid values = no site.
  `/audit` stays realm-wide (admins only).

### D-043 — Effective incident values (F7, amends D-009)
- **Date:** 2026-10-12 · **Status:** Accepted
- Reads, filters, dashboard and exports use the latest amendment per field
  (`incidents_effective` view) with `amended` + `original_*`; the stored
  original row never changes.

### D-044 — Route snapshots (F9)
- **Date:** 2026-10-12 · **Status:** Accepted
- A session stores its route's checkpoints at start; progress, reports and SLA
  use the snapshot. Scan matching uses the current route so a QR regeneration
  (D-037) takes effect immediately.

### D-045 — Exports and paging (F5)
- **Date:** 2026-10-12 · **Status:** Accepted
- `format=csv|xlsx` on every report; server-side PDF for the incident log and
  incident detail (DejaVu fonts embedded). Limits 50 000 rows (CSV/XLSX) and
  2 000 (PDF) → 400 `export_too_large`; never silent truncation. Paged lists
  return `X-Total-Count` / `X-Truncated`.

### D-046 — Retention and PII (BE-S9, UU PDP)
- **Date:** 2026-10-12 · **Status:** Accepted
- Hourly retention job: visitor logs + photos 365 d, selfies 365 d, attendance/
  scan GPS 365 d, notification bodies/recipients 180 d, evidence photos kept
  (`RETENTION_*_DAYS`, 0 = forever); all object versions deleted. `audit_log` is
  never purged in v1. Visitor ID numbers AES-GCM encrypted (HKDF from
  `SETTINGS_ENCRYPTION_KEY`, info "securepatrol pii v1"), masked except on the
  visitor detail for admin/supervisor.

### D-047 — Channels in code, `incident_filed` (F8, F10)
- **Date:** 2026-10-12 · **Status:** Accepted
- Channel registry `notification.Channels` replaces the DB CHECK
  (`GET /notifications/channels`). `incident_filed` fires for every incident,
  next to `incident_high` (D-035).

### D-048 — Site floor plans (F3, implements D-035)
- **Date:** 2026-10-12 · **Status:** Accepted
- Admin-uploaded floor-plan images per site (write-once, max 20); checkpoints
  carry `floorplan_id` + relative `plan_x`/`plan_y` (0..1); a plan can be deleted
  only when unused. `GET /patrol/live` returns plan positions and last scan
  (fixed number of queries).

### D-049 — Tablet health beacon, incident GPS
- **Date:** 2026-10-12 · **Status:** Accepted
- `POST /device/telemetry` (≤ 1/min) stores the latest beacon in
  `devices.health`, shown in `GET /devices`; gauge `sp_device_outbox_pending`.
  Incidents accept optional `gps_lat`/`gps_lng`, kept as evidence.

### D-050 — Notification channels: e-mail and WhatsApp only
- **Date:** 2026-10-13 · **Status:** Accepted (user decision; supersedes the
  "LINE/Telegram in v2" parts of D-010 and D-047)
- LINE and Telegram are dropped from the roadmap. The channel registry stays as
  the internal validation mechanism (no DB CHECK), with exactly `email` and
  `whatsapp`; unknown channels are rejected (`invalid_channel`).

### D-051 — Monthly recap counts guard-days (F13, FR-REP-05)
- **Date:** 2026-10-13 · **Status:** Accepted (user decision)
- The recap (`/reports/attendance/monthly`, exports, `monthly_recap` e-mail and
  WhatsApp) counts **guard-days**: a calendar day in the site's time zone, keyed
  by the shift's scheduled start (an overnight shift counts on its start day and
  month); all shifts of a guard on one day are one day.
- Day status after overrides: absent if any shift is absent, else late if any
  is late, else present; a day with only pending shifts is `upcoming`.
  `early_out_days` = days with at least one early departure. A guard is counted
  per site for the shifts scheduled there.
- Per-shift fields keep their names (KPI rates stay per shift); responses add
  per-site `totals`; exports end with a total row; e-mail/WhatsApp in the site's
  language. Indonesian zones have no DST.

### D-052 — Keycloak 26 (supersedes the Keycloak 24 parts of D-034 and the "Keycloak 24 profile" note in D-041)
- **Date:** 2026-10-13 · **Status:** Accepted (user decision)
- Keycloak `26.8.0` pinned by digest, stock image with `start`. Hostname v2
  `KC_HOSTNAME=KEYCLOAK_PUBLIC_URL` (issuer unchanged:
  `https://<host>/auth/realms/<realm>`); `xforwarded` headers trusted only from
  the stack network; nginx drops client `X-Forwarded-Prefix`. Health and
  metrics only on management port 9000 (`/auth/...`), never published/proxied.
- Bootstrap admin via `KC_BOOTSTRAP_ADMIN_*` (preflight rejects the old
  `KEYCLOAK_ADMIN*` names).
- Token contract: Full Scope Allowed off on web, tablet and admin-api clients
  with explicit role scope (web: the 5 web roles; tablet: `device`; admin-api:
  its 4 realm-management roles); the tablet client always has default scope
  `basic` (`sub`). Device accounts keep a full profile (VERIFY_PROFILE).
- Every Keycloak update migrates its DB one way: backup → deploy →
  `make keycloak-smoke`. Rollback = previous image + pre-upgrade dump restored
  with `RESTORE_FRESH=1`. Rehearse the 24→26 migration on a copy of the
  production Keycloak dump first. keycloak-js follows its own 26.x line.

### D-053 — Product name GARDA (rebrand from SecurePatrol)
- **Date:** 2026-10-14 · **Status:** Accepted (user decision)
- The product is called **GARDA** (all caps, no tagline) everywhere users see
  it: web, tablet app, e-mail/WhatsApp texts, exports, Keycloak display names
  (`GARDA — <client>`), alerts, dashboards and docs. Tablet app id
  `id.co.garda.tablet` (Android + iOS); nothing was deployed, so no migration.
- Technical identifiers keep `securepatrol` (Go module/binary, Dart package,
  Keycloak client and realm IDs, database/MinIO/Redis names, `sp_` metrics, `SP1:`
  QR prefix, HKDF info strings, method channel, Docker images/network):
  renaming them would break tokens, keys and data for no user benefit.
- One icon source `branding/icon.svg`; `branding/generate.sh` produces every
  web/PWA/launcher icon and the web and tablet brand marks render that icon. The
  web app ships `/manifest.webmanifest` (needed for iOS web push).

### D-058 — Flutter 3.47 toolchain (supersedes the Flutter 3.24 pins of D-039/D-057)
- **Date:** 2026-10-16 · **Status:** Accepted
- Tablet app on Flutter 3.47.7 (Dart 3.13), AGP 9 / Gradle 9.1 / Kotlin 2.2,
  Java 17; CI pins the same `FLUTTER_VERSION` — keep it equal to the developers'
  `flutter --version`. AGP 9 needs `buildFeatures.resValues` for the FCM
  resources written from the dart-defines.
- Plugins moved to current majors (Android API 35+): firebase_core 5,
  firebase_messaging 17, flutter_local_notifications 22, flutter_secure_storage 11
  (its own Keystore ciphers; EncryptedSharedPreferences is gone — no tablets
  were deployed, so no data migration), connectivity_plus 7, image_picker 1.2,
  timezone 0.11; the geolocator_android pin is gone.
- FCM still uses registration tokens (`getToken`, deprecated in
  firebase_messaging 17) because the backend sends via the FCM HTTP v1 API with
  tokens; moving to Firebase Installation IDs (`register()`/`onRegistered`) is a
  backend + app change for later (docs/maintenance.md).
- Dependabot for `mobile/` is active again (minor/patch, monthly).

### D-059 — Checkpoint GPS positions are learned from scans (supersedes the manual `lat/lng` of D-014/D-035)
- **Date:** 2026-10-20 · **Status:** Accepted (user decision)
- Admins no longer type checkpoint coordinates; the route editor only places
  checkpoints on the floor plan (D-048). A floor-plan position is not a GPS
  position, and a web map would need a foreign tile origin (CSP, on-premise).
- `lat/lng` on route checkpoints are server-owned: POST/PUT ignore submitted
  values and an edit keeps the stored ones (same checkpoint `id`).
- Worker job `checkpoint_positions` (every 6 h) sets each checkpoint to the
  median GPS fix of its QR scans of the last 30 days, once there are ≥ 5 such
  scans by ≥ 2 guards; manual check-ins and `qr_invalid` scans are ignored.
  The median shrugs off outliers and follows a QR sticker that was moved.
  Sessions keep their route snapshot, so new positions apply to sessions started
  afterwards. `gps_far`/`too_fast` stay off until a checkpoint is learned.
- Known limit: if every early scan is made from the wrong place (e.g. a
  photographed QR scanned at the post), that place is learned. Scan photos,
  `qr_invalid` and the live patrol view remain the checks for that case.

### D-060 — Sites are deactivated (soft delete), never hard-deleted
- **Date:** 2026-11-17 · **Status:** Accepted (issue #34)
- `sites.active` (migration 009). Hard delete would cascade over attendance,
  patrol and incident history, so there is no `DELETE /sites/:id`.
- `PATCH /sites/:id/deactivate|activate` (admin). Deactivating is refused (409)
  while the site has shifts starting in the future or active tablets.
- `GET /sites` returns active sites only; admins can pass `include_inactive=true`.
  Inactive sites are read-only (PUT answers 409 `site_inactive`) and skipped by
  scheduler jobs (`ListAllSites`). `GET /sites/:id` still works for history.


### D-061 — HR no longer receives `attendance_review` pushes
The review queue (`/attendance?tab=review`, `reviewAttendance`) is admin/supervisor only, so the push linked to a page HR cannot open (#40). HR is dropped from the `attendance_review` default audience; HR keeps `absent` and `late_clock_in`. Supersedes the HR default of D-007's push matrix.

### D-062 — Live patrol updates: WebSocket nudge (supersedes the "polling first" of D-014)
- **Date:** 2026-11-18 · **Status:** Accepted
- `GET /api/v1/ws/patrol?ticket=` pushes `{"type":"patrol_changed","site_id"}` when a
  patrol of the site starts, gets a new scan or ends. No patrol data travels on the
  socket: the web client refetches `GET /patrol/live`, so permissions and payload stay
  in one place.
- Auth: browsers cannot set `Authorization` on a WebSocket and a JWT in the URL would
  reach proxy logs, so `POST /ws/ticket {site_id}` (Bearer, same roles and realm/site
  check as `/patrol/live`) returns a 30 s single-use ticket. The socket route sits
  outside the JWT chain; the ticket is its credential.
- Cost: an in-process hub (`internal/livehub`), no new service. Limit: single API
  instance (the worker does not publish; its automatic session closing is covered by
  polling). To scale out, swap the hub for Redis pub/sub behind the same API.
- Polling stays as the fallback: 60 s while connected (safety net), 10 s while not.
  Max 50 sockets per site. CSP `connect-src 'self'` covers same-origin `wss:` in
  current browsers, so the CSP is unchanged.

### D-063 — Project skills for agents live in `.claude/skills/` and are committed

- `.claude/skills/` is tracked (the rest of `.claude/` stays ignored), so every agent on
  every PC gets the same skills.
- `verify`: drives the web dashboard on the demo build under the production CSP and keeps
  evidence in `.claude/verify/evidence/` (ignored). A pass there proves the web app only,
  not the API, SQL or Keycloak; the skill names the tiers for those.
- `sos-delivery`: an exhaustive model check of the SOS delivery outbox (claim, lease,
  retry, give-up, ops alert). A change to `notification/worker.go` or
  `repository/notification_outbox.go` runs `node .claude/skills/sos-delivery/check.mjs`
  and updates the model with the code. Plain Node, no new dependency.
- Open finding F1 from that check: `MarkDeliveryFailed` and the `ops_sos_undelivered`
  alert are two transactions, so an SOS delivery can end `failed` with no ops alert
  (Publish error, or the process dies in between). Not fixed here; tracked in PROGRESS.md.

### D-064 — An SOS delivery gives up in one transaction with its ops alert (closes finding F1 of D-063)

- `Worker.deliver` used to run `MarkDeliveryFailed` and then publish `ops_sos_undelivered`
  in a second transaction. A publish error, or a process death in between, left the SOS
  delivery `failed` with no ops alert, and nothing claimed it again.
- Now the store's `MarkFailed(ctx, id, msg, also)` runs the status change and
  `Notifier.Stage` of the ops alert in one transaction. When it fails the row stays
  queued and leased, and the last attempt is made again after the lease.
- A failed `MarkFailed` no longer counts as a failed delivery in the metrics (it is
  counted when it commits).
- Still configuration, not code: with no ops alert rule for `ops_sos_undelivered` the
  alert has no recipient (`stageOps` logs a warning).
- Checked by `TestUndeliveredSOSFailsOnlyWithItsOpsAlert` and by the model in
  `.claude/skills/sos-delivery` (`NoSilentLoss` now holds; `mutant-alert` is the old shape).

### D-065 — A tablet SOS acknowledgement counts only with a verified PIN; without one it is noted and the alert stays open

- Before: `POST /sos/:id/acknowledge` from a tablet needed only `X-Guard-ID` of a supervisor.
  Whoever held the device token could close an alarm for everyone, with no trace of that.
- Decided by the product owner (2026-11-22): do not refuse the unverified acknowledgement
  (a supervisor who unlocked the tablet offline has no guard token), record it apart.
- Verified guard token, or a web user: `acknowledged_by/at`, as before.
- No verified guard token: `unverified_ack_by` (guard name) and `unverified_ack_at`
  (migration 010). The site's tablets get `sos_ack` once and `GET /device/sos` stops
  listing the alert. `acknowledged_at` stays NULL, so the web banner, the unacknowledged
  counts and the `sos_unacknowledged` reminders continue until a verified or web
  acknowledgement. The web SOS list shows who responded on the tablet.
- Accepted limit: a holder of the device token can still quiet the tablets of that site.
  They cannot quiet the web, push or e-mail/WhatsApp side.
- After an unverified response the alert is closed from the web in practice: the tablets no
  longer list it, so the app cannot offer a second, verified acknowledgement (the API would
  accept one).
- The acknowledgement carries no event time. One that was queued offline with a valid token
  and synced after the token expired is recorded as unverified; the web then asks to confirm.
- Tablet app: no change. Its "SOS acknowledged" message does not yet tell the two cases apart.

### D-066 — client-readonly keeps receiving signed checkpoint QR codes

- `GET /patrol/routes` returns valid signed QR payloads to `client-readonly` (audit 2026-11-21).
- Decided by the product owner (2026-11-22): keep it. The codes are printed and stuck at the
  checkpoints, so they are not secret from anyone on site; the client prints sheets too.
- The protection of a scan is the tablet, the guard and the scan radius, not the secrecy of the code.


### D-067 — Public certificates through `scripts/acme.sh` (certbot webroot), kept next to the private CA

- Convention change (TAQ-10): `make acme-issue` / `make acme-renew` (`infra/scripts/acme.sh`) obtain and renew a
  Let's Encrypt certificate with certbot in a container, validate it with the preflight rules, install it as
  `nginx/certs/cert.pem` + `key.pem` and reload nginx. The private CA flow (`make certs`) stays the default.
- `docker-compose.app.yml` mounts `infra/acme/webroot` into nginx at `/var/www/certbot` (the `:80`
  challenge location already existed); ACME state in `infra/acme/config` is git-ignored.
- Tested against a local Pebble ACME server only; a real Let's Encrypt issue needs a public hostname (open item in the runbook §6).

### D-068 — A platform-admin-only user has no sites: the web does not ask for `/sites`

- **Date:** 2026-11-23 · **Status:** Accepted (TAQ-41; default taken by the agent, owner may overrule)
- `platform-admin` is install-wide (D-025, D-032) and belongs to no site. `GET /sites` (and every other
  site-scoped route) stays realm-role only, so the API answers it with 403 - least privilege, and no
  cross-realm site list is built for the operator. An operator who also holds a realm role (usually `admin`)
  sees that realm's sites as before.
- The bug was in the web: `SiteProvider` fetched `/sites` for everyone, so an operator-only login got a 403 on
  every page and the header said "No sites yet". New capability `viewSites` (the four realm roles); the query
  is `enabled` only with it, and the header shows "Install-wide (no sites)" instead.
- Install-wide pages (Settings: channels, backups, ops alerts/log) do not need a site. A site-less platform
  view across realms (site/guard overview per realm) is not planned; it would need its own endpoints.

### D-069 — Per-site hash chain over attendance, scan and incident records (TAQ-17)
- Migration 011: `record_chain` (append-only, like `audit_log`) + `record_chain_heads`. Each write of an attendance
  record, checkpoint scan, incident or incident amendment appends an entry in the same transaction
  (`repository.inTx` + `chain_append`): `record_hash` = sha256 of the record's canonical form, `entry_hash` =
  sha256(version, site, seq, kind, record id, record_hash, prev_hash, origin, created_at). The first `prev_hash` is a per-site genesis value.
- Canonical form: the listed columns as jsonb text (keys sorted), timestamps in UTC, function-pinned session settings.
  Columns added later are not covered until a new `hash_version` lists them (a new column is not a break).
- Order: `chain_append` locks the site's head row, so writers of one site take turns; `seq` has no gaps.
- Every legitimate change (clock-out, status, override, retention clearing GPS/photos) appends a new entry; the
  verifier compares the live record with its latest entry. `chain_first_break(site)` / `repository.FirstChainBreak`
  returns the first broken seq (gap, link, entry content, record edited/deleted, dropped tail). Endpoint/CLI: TAQ-18.
- Existing rows are chained by the migration (`origin = 'backfill'`, oldest first per site): they vouch for the state
  at migration time only. Run the migration with the app stopped; later unchained writes by old code are not flagged.
- Also found: records with no chain entry (forged inserts, or entries deleted together with the head), a missing
  or mismatching head, reordered entries. The head row only advances by one (trigger); deleting or resetting it is blocked.
- **Open limit (not solved here):** this detects edits and deletions made *outside* the application path. The app/owner
  role (the one that runs migrations and owns the tables) can disable the triggers, call `chain_append` and
  `chain_entry_hash` and advance the head by one (the tests do `ALTER TABLE ... DISABLE TRIGGER USER` through the app
  pool), so an edit followed by `chain_append` is chained as the new truth, and anyone with superuser rights can
  rewrite records, chain and head together. Hardening follow-ups: split the migration owner from the runtime role and
  REVOKE EXECUTE on `chain_append`, together with the signer service. Closing it needs an external anchor (head hash published outside the
  database) or signed heads. It is not "verifiable without trusting the operator" yet; the owner decides how to handle it.

### D-072 - Time-bound checkpoint QR codes (TAQ-19)

- **Date:** 2026-11-26 · **Status:** Accepted (defaults taken by the agent, owner may overrule)
- The printed text is now `SP2:<checkpoint id>:<from>:<to>:<sig>` (Unix seconds). `sig` is the first 22 base64url
  characters of HMAC-SHA256 over `SP2:<id>:<qr_version>:<from>:<to>` with the **same QR key** as D-037 (HKDF info
  unchanged, so `QR_SIGNING_SECRET` rotation and *Regenerate QR codes* still invalidate every print). The `SP2:`
  prefix is inside the signed text, so an SP1 signature cannot be replayed as SP2.
- Issued on every read: `GET /patrol/routes`, `GET /patrol/routes/:id` and the create/update/regenerate responses
  decorate each signed checkpoint with a window of `[now, now + QR_WINDOW]`. Nothing is stored; **the print flow for
  admins is unchanged** - printing issues a fresh window.
- `QR_WINDOW` default **720h (30 days)**, allowed 1h..8784h. Reason: a printed sticker cannot rotate, so the window
  is the replay horizon of a photo of the sticker and also the reprint interval. Short windows would make guards'
  scans stale on schedule. Per-site / per-route windows are not built (simpler first).
- Verification uses the scan's **event time** (`scanned_at`) with `QRSkew` = 10 min at both ends for tablet clock
  drift, **and** the server's receipt time: `scanned_at` is client-supplied and `ClientTime` accepts anything from the
  last 7 days, so the event time alone would let a photo of a code that expired days ago be backdated into the
  window. A scan is therefore `qr_stale` unless the event time is inside the window **and** it is received no later
  than `QROfflineGrace` (24 h) + skew after the window ends. A scan captured offline inside the window still
  verifies when it syncs, including up to a day after expiry; the offline queue does not need the window open.
- **Replay horizon:** window + 10 min + 24 h (about 31 days), not window + 7 days. Remaining limit: a guard who
  is offline (or whose tablet clock is set back) and lies about the time can still replay a photo of a code until
  that horizon; `late_sync`/`clock_ahead` and the GPS/photo checks are the other signals. A genuine offline scan
  synced more than a day after the window ended is flagged, not dropped.
- Stale scans are **accepted and flagged `qr_stale`** (never rejected, never dropped), like `qr_invalid` (D-037):
  an offline scan older than the window must not be lost, and a wrong clock or a late reprint must not stop a
  patrol. A genuine windowless `SP1:` code is flagged `qr_stale` too (reprint to get a window); the tampered
  window, wrong version or wrong key remain `qr_invalid`. Both count as flagged scans for review.
- Tablets still never receive payloads; the mobile app parses SP2 only to find the checkpoint, forwards the raw text
  with `scanned_at`, and does not judge the window (no key). The clock-skew and offline rules are the server's.
- Known limits: `scanned_at` is client-supplied (bounded by `ClientTime`, plus `late_sync`/`clock_ahead`), and the web
  session-progress view still shows the stored windowless SP1 text. The signed-heads signer is a separate task.

### D-070 — Fraud-signal dashboard: review marks live in their own table

- **Date:** 2026-11-26 · **Status:** Accepted (TAQ-21; defaults taken by the agent, owner may overrule)
- `GET /flags` lists the existing plausibility flags (D-035) across attendance, scans, sessions, incidents, SOS,
  defects and visitors, one row per flag; `POST /flags/review` marks one reviewed. Roles: `admin`, `supervisor`
  (same as the attendance review queue). Read-only for `hr` and `client-readonly`: they get 403.
- The mark is a row in `flag_reviews` keyed by (kind, record id, flag). The flagged record is never written, so
  records covered by a hash chain stay intact. The first review wins; there is no un-review.
- `qr_unsigned` (legacy plain QR) is hidden unless asked for, as in the patrol report's flagged-scan count.
- A repeat review (also two at once) keeps the first reviewer, time and note and answers `already_reviewed: true`;
  the UI says so. `flag_reviews` rows cannot be updated (trigger in migration 012). A REVOKE was not used: the app
  role owns its tables (infra/postgres/init/01-roles.sh has no separate migration role), so it would not bind.
- `GET /flags` needs `from` and `to` (max 92 days) and offset <= 5000; ids, sites and days are filtered inside each
  record table before the union.
- The record link carries `?site=` (the page switches the top-bar site) and, for attendance, scans, sessions and
  incidents, `?date=`.
- The page has its own site/guard filters (all sites by default) instead of the global site selector, like the
  audit log; it is realm-wide. "Open record" opens the right page, tab and (attendance) day; the pages do not
  focus a single record yet.

### D-071 — Signed chain heads, signer service, owner/runtime role split (TAQ-56)
- Closes the "edit laundering" limit of D-069 as far as it can be closed in software: a separate **signer** container
  (own uid 10010, Ed25519 key in a `0400` file on its own volume, DB role `sp_signer`: SELECT on the chain tables,
  INSERT on `signed_heads` and `keyring`) signs `{site, seq, entry_hash, time, key_id}` hourly, at the site's day end
  and on demand. It refuses a lower seq, a different hash at a signed seq, a changed entry at its last signed seq and
  broken links since. Migration 013 also enforces the first two with a trigger (the signer role cannot bypass it).
- `signed_heads` and `keyring` are append-only. Keyring: `genesis` (epoch 1), `rotation` (same epoch; signed by the new
  key and the old key), `new_epoch` (after loss/compromise; signed by the new key only, so every client must re-pin its
  fingerprint out of band). A key is retired when its successor appears; heads it signs later are refused.
  `signer.VerifyHeads` / `repository.VerifyChain` = chain check + signatures + "the entry at each signed seq still
  has the signed hash" + "the chain still reaches the highest signed seq". It catches a rewritten and re-chained
  past, which `chain_first_break` alone accepts. Endpoint and offline CLI: TAQ-18.
- **Role split.** The migration owner (`APP_DB_USER`, `MIGRATION_DATABASE_URL`) owns the tables; api and worker run as
  `sp_runtime` (DML, no ownership, no DDL, no write on the chain/signer tables, cannot `DISABLE TRIGGER`). New tables
  reach it through default privileges. Without the roles (dev DB) the grants are skipped and one role owns everything.
- **EXECUTE decision.** `chain_entry_hash` and `chain_links_break` are revoked from PUBLIC (runtime has no direct access;
  `chain_first_break` and `chain_append` now run as the owner, `SECURITY DEFINER`, fixed `search_path`).
  **`chain_append` stays executable by `sp_runtime`**: the repository calls it in the transaction of every record write
  and a trigger-based redesign would rewrite D-069. Compensating controls: it is `SECURITY DEFINER` so the runtime role
  needs no write access to the chain; it only appends an entry that reflects the record's *current* state (visible, with
  `origin` and time); the past entries are append-only and anchored by `signed_heads`.
- **Does not buy:** the app role can still edit a record and chain the false state as a new entry; a superuser/host
  owner can rewrite database and chain, but then not the signed past, unless they also take the signer's key (separate
  volume/uid; an operator with root on the host can read it: file-based key, TPM sealing is the upgrade path, no HSM) or
  the client's pinned fingerprint. Claim wording: "tamper-evident history anchored outside the app", not "no trust in the vendor".
- **The signer does not trust the database for its memory (review of #66).** `signed_heads` is writable by the owner role,
  so on its own it is no defence: wipe it, rewrite the past, re-chain, and the signer would sign the rewrite with the
  same legitimate key. The signer therefore keeps its own append-only record, `/keys/signed-heads.jsonl` on its volume,
  with every head (and signature) it signed, written and fsynced BEFORE the database insert. It refuses a lower seq or a
  different hash at a seq in that file, whatever the database says, and when the file holds heads the database lacks it
  refuses to sign that site, logs "SIGNED HEADS LOST FROM THE DATABASE" and the health goes red (the one repaired case:
  the newest head, when the chain still holds exactly that entry, i.e. a crash between disk and insert). `signer
  restore-heads` re-inserts from the file after the loss has been looked at. `signer export` writes the heads (from the
  file) and the keyring as JSON, to be copied off the box (daily delivery: TAQ-22). `signer verify` also checks the file.
- Verifier rules (review of #66): a key is trusted only if reachable from a pinned fingerprint (a pinned key is trusted as
  such; with no pin at all only the first genesis key); a key that more than one valid handover leads away from is a fork
  and none of its successors is trusted; site ids are validated and canonicalised (lowercase, hyphenated) before signing and
  in the payload; the table checks hash/signature/key lengths; a chain with entries and no signed head is `UNSIGNED`;
  `--max-age` reports `STALE` when entries follow the newest head and that head is older than the limit (a quiet site is
  never stale).
- **What remains.** Someone who controls the host as root and can write the signer volume (or has the key) can rewrite
  the file and the database together and sign a rewritten past. This raises the bar from "database owner" to "host root
  plus the signer volume", and the export gives an anchor that can leave the box: once a head has been copied off
  (TAQ-22) or pinned, even that attacker cannot change what was already anchored without it showing. Between two
  exports the newest heads are only as safe as the host.
- Migration numbers: 011 (#63), 012 (#65, TAQ-21), 013 (this). golang-migrate tolerates the gap while 012 is missing, but
  a database that has applied 013 would skip a later-arriving 012: merge order is #63, #65, #66.
- The signer binary ships in the api image (`/app/signer`) and runs as its own service; a minimal separate image is a
  later hardening. The key is created at install time (`make signer-key`), never in an image, `.env` or log.

### D-073 - Chain verification: one verifier, a bundle, an endpoint and an offline CLI (TAQ-18)
- **One engine.** `internal/chainproof` verifies a *bundle* (pure Go, no database). The online endpoint builds the bundle
  from the database and runs the same `Verify`; the offline `garda-verify` reads the bundle from a file. Same data, same
  answer. It reuses the signer's key rules (`signer.NewTrust`: pins, rotation, forks, retirement) and recomputes the
  hash_version 1 entry hash of migration 011. It does not touch chain writing or signing.
- **Bundle** (zip, `garda-chain-bundle/v1`): `manifest.json` (site, range, `anchor_seq`, seq range, the chain's own head, sha256 of
  the other files), `entries.jsonl`, `heads.json` + `keyring.json` (the `signer export` shapes; public keys and signatures only),
  `README.txt`. The sha256 of `manifest.json` is the bundle's integrity hash (header `X-Bundle-SHA256`, printed by the CLI): it
  catches damage and a casual edit; an edit made together with the manifest is caught by the chain and the signed heads.
- **Record data.** Each entry carries the exact text that `record_hash` hashes (`record`) for the newest entry of a record
  (new function `chain_record_canonical`, migration 014; a test fails if it drifts from `chain_record_hash`). Older states are
  not kept anywhere, so superseded entries are checked as chain links only (`record_state`, `next_seq`); `records_not_checked`
  counts entries whose next state lies beyond the range. A record deleted or edited in the database shows as such.
  The text holds personal data (guard ids, GPS, descriptions, photo keys), so the export is `admin`/`supervisor` only; the
  verify result (no content) is also open to `client-readonly`.
- **Range by checkpoint.** A date range maps to a seq range; the bundle starts at the newest signed head before it (the anchor:
  its signature vouches for the prev_hash of the first entry) and ends at the first signed head at or after it (or the chain's end).
  A month therefore costs the distance between heads, not the site's history. With no earlier head it starts at the genesis value.
  Tests show the range gives the same first break as the full check for any edit inside it; an edit before the anchor is outside what
  that range proves (the full check finds it). Not covered by the bundle: records with no chain entry at all (`chain_unchained_records`
  scans the whole site) and the age of a *range* that nobody asked about; an empty range is reported as "no entries".
- **Bounded cost.** Online: read-only repeatable-read transaction, `SET LOCAL statement_timeout` 15 s, ≤ 20 000 entries,
  two at a time per process; over the limit or timed out -> 400 `verify_too_large` ("use the offline bundle"). Export: 60 s, 250 000
  entries. Index `(site_id, created_at)` finds the range without a scan. No background job: a result is returned or refused.
- **Trust.** The CLI refuses to run without `--pin` (or the explicit `--trust-first-use`, which says so in its output). Wrong fingerprint
  = exit 4. Exit codes: 0 valid, 1 chain/record broken, 2 usage, 3 bundle unreadable/changed, 4 head/key/signature, 5 UNSIGNED, 6 STALE
  (`--max-age`, default 26 h), 7 UNSIGNED TAIL, 8 UNVERIFIED RECORDS, 9 NO ENTRIES, 10 RANGE MISMATCH, 11 RANGE NOT AUTHENTICATED, 12 UNVERIFIED RECORDS ACCEPTED. A broken chain or head outranks
  the rest; the first break by seq wins.
- **Review hardening (PR #67): the bundle builder is not trusted.** Whoever builds the bundle must not be able to get a plain VALID:
  (1) a bundle with no entries is NO ENTRIES (9), never valid: a signature cannot show that a site had none. (2) Entries after the
  newest signed head are UNSIGNED TAIL (7) (STALE if that head is old); the CLI prints the newest head's `signed_at` and `exported_at`,
  and warns when the bundle is older than `--max-age`. (3) A record said to be superseded by an entry beyond the bundle is UNVERIFIED
  RECORDS (8), not skipped; `--allow-unverified-records` accepts it and the output still says `VALID WITH UNVERIFIED RECORDS`.
  (4) The manifest range is only a claim: `--expect-from/--expect-to` (dates, site zone) require the anchor head to be signed before the
  range starts and the newest head after it ends (else RANGE MISMATCH, 10); without them the output says `NOT AUTHENTICATED`. To make that
  possible the exporter now picks the anchor as the newest head signed at or before `from` and the end as the first head signed at or
  after `to`. Entries must also fit the manifest range. Cost: a bundle may start up to an hour earlier and end later than the range.
  (5) Online: no pin -> `valid: null`, `trust: "unverified_trust"` (the server vouches for itself); `valid_pinned` when a pin is given.
  (6) Second review: no silent exit 0. Without `--expect-from/--expect-to` the result is RANGE NOT AUTHENTICATED (11) (a cut at an older head, a
  late anchor and a replayed old bundle are otherwise indistinguishable from a good one); `--no-range-check` restores exit 0 and prints
  `VALID (range not checked)`. `--allow-unverified-records` no longer gives exit 0: 12, with the count and share of entries not checked.
  An expected range ending today or later cannot pass (a head cannot be signed after the end of today). The online endpoint passes the
  requested range itself (`NoRangeCheck`); read `status`, not `valid`. Follow-up issue (not in this PR): an on-demand "sign head now" at
  export time, and extending the bundle end to cover `next_seq` heads / shipping superseding entries.
  Verify and export have separate slots (2 each), one running and 6 per minute per user, and the zip held in memory is capped (256 MB).
- **Does not do:** prove the date range is complete without `--expect-*` (the heads before and after it prove nothing is missing *between*
  them); defend against a host root plus the signer's key volume (no key custody boundary is left to cut); replace the signer's own record
  (`signer export` heads can be cross-checked by hand; an `--anchor` option is a follow-up with TAQ-22).
- **Known gaps (review notes).** Exports are not audit-logged yet (they hold personal data; admin/supervisor only): add with the audit work.
  The manifest file hashes only catch damage and careless edits, not a forger; the chain and the signed heads do the protecting.

### D-074 - Signed monthly proof pack (TAQ-20)
- **What.** `GET /sites/:id/proof-pack?month=&lang=` returns a PDF (`internal/proofpack`, built with the existing `export.Doc`
  on go-pdf/fpdf: no new dependency, no migration). It holds the month's attendance (guard-days and shifts), patrols,
  incident counts by severity and warning-flag counts (TAQ-21), per day and per guard (names and counts only: no employee
  id, photo, GPS or incident text), the chain section (entries in the month, the chain head, the newest signed head with
  seq, signed_at, key_id, signature, and the key fingerprint to pin) and, on its own last page, the steps to check it with
  `garda-verify` and the "What VALID does NOT prove" list. English and Indonesian ("Satpam"); default is the site language.
- **Same engine, no second opinion.** The chain section comes from `chainproof.Export` and `chainproof.Verify` (the code
  behind the export and `garda-verify`), run for the month with `--expect-from/--expect-to` as the instructions tell the
  reader. The pack never signs, hashes or judges the chain itself. The command printed on the last page is the one that
  gives the result the pack states.
- **Honest status.** `signed` only when `Verify` says VALID, i.e. a signature made after the month ended covers the last
  entry. No signed head, entries after the newest one, or a newest head older than the end of the month is **UNSIGNED
  TAIL**, in a banner on the first page and again on the last; a broken chain is **CHAIN CHECK FAILED**; a month without
  chain entries is **NO ACTIVITY** (a pack, not an error, and not a proof that nothing happened). The "passed" wording says
  the server checked itself and points to the client's own check. The current month can be generated; it says it is not over.
- **Who.** `admin` and `supervisor` (the export's roles; the pack names guards and counts, the bundle behind it holds
  record text). Another realm's site is 404. It uses the chain export's slots, per-user limit and size limits.
- **Schedule.** Job `proof_packs` (every 10 minutes, same window as the monthly recap: from 07:00 site time on day 1 to day 5)
  keeps the previous month's pack in the backups bucket. Rules: `proof-packs/<site>/<month>.pdf` (final) is written once, only
  when the pack's status is `signed`, and a month that has it is skipped. Until then the latest pack is kept as
  `<month>.open.pdf` whatever its status (`unsigned_tail`, `failed`, `not_proven`, `no_activity`); the status is stored as object
  metadata (`Proofpack-Status`) and served as `X-Proofpack-Status`, so an open copy can never be mistaken for a signed one. The
  open copy is written at the first run and replaced by the latest pack in the first ten minutes of each hour (the signer signs
  hourly), never after the final copy exists. A month too large to check here (or timing out) still gets a pack, `not_proven`,
  saying the chain was not checked. Existence checks and a conditional write make a rerun, a second worker or a crash harmless.
  `?stored=true` reads the kept copy (final first), with the same per-user limit and slots as the other chain reads.
  A month nobody generated before the window closed has no kept copy: generate it from the web.
- **Figures are not signed (review of PR #68).** The attendance, patrol, incident and flag figures are read from the database
  when the pack is made; `garda-verify` does not check them and no signature covers them. The PDF says so directly under the
  summary heading ("as of <time>; not signed"), in the signed banner ("record chain only") and as a "does NOT prove" bullet.
  Records changed again after the month are counted in the chain section, and `unverified_records` has its own banner.
  The chain and the figures are read in one snapshot inside the export's slot and statement timeout. Guards whose only record
  is an incident get a row, so the table adds up to the total.
- **Known, later.** Empty detail in "CHAIN CHECK FAILED. ." when the verifier gives no reason; `time.Now` vs `service.Now`;
  a stored copy is always in the site language whatever `lang` is asked; the flagged-scan count (session start) and the flag
  table (event time) use different time bases; the hourly retry gate is `now.Minute() < 10`; an empty month is retried hourly
  for five days; a signer outage of about four days or more leaves only an open copy and no alert.
- **Web.** Reports → Proof pack (admin, supervisor): month, language, download the pack, the kept copy, and the export bundle
  its last page asks for (`GET /sites/:id/chain/export`, unchanged).
- **Limits kept.** The pack is made from the database as it is now; garda-verify on a fresh export is still the check that
  does not trust the server. Pinning needs the fingerprint from installation: the one printed in the pack is the server's
  claim, and the instructions say to compare it with the one the client holds.
- **Added (TAQ-57).** The endpoint answers 400 `verify_too_large` for a month that is too large (or too slow) to check, while only the scheduled job writes a pack with status `not_proven` for it. A kept copy that is not the final signed one downloads as `proof-pack-<site>-<month>-<lang>.open.pdf` and the web shows the status that came with the file.

### D-075 - Verification usability: sign on export, amended records, online states, export audit (TAQ-58)
- **Status.** Accepted 2026-11-27. Follows D-071 (signer), D-073 (verification), D-074 (proof pack). Migration 015. Does not change the
  verifier's rules, the exit codes or the signer's refusal rules.
- **Why.** Four things made the honest case look like the bad one: a bundle ending today was `UNSIGNED TAIL` (exit 7) until the next hourly
  head; a record amended after the bundle's end head gave exit 8, so `--allow-unverified-records` became habit; the online check showed
  `unsigned_tail`, `unverified_records` and `no_entries` as `valid:false`, like a broken chain; and exports, which hold personal data, left no trace.
- **Sign on export.** Before the snapshot (so the snapshot sees the new row), the bundle export, the proof-pack endpoint, the stored-pack
  job and the scheduled job call the signer's existing on-demand `POST /sign` (`signer.Client`, `SIGNER_URL`, internal network only, 8 s). The
  signer decides: its refusal rules (lower seq, other hash at a signed seq, broken links, lost heads) are untouched and a refusal is passed on, never
  retried or worked around. An unreachable, refusing or unconfigured signer never fails the export: the bundle is made, ends on whatever signed
  head exists, and says why in `manifest.json` (`signing`, `signing_reason`) and `X-Bundle-Signing`. The manifest is unsigned and only explains: the
  verifier still decides from the signatures (a manifest claiming "signed" cannot turn an unsigned tail into valid; tested). The online check never signs.
  *Rate limit:* a head obtained for a site is reused for 10 s (`signer.ReuseWindow`, per API process), so a burst of exports signs once; entries made in
  those seconds can still be an unsigned tail. An unchanged head is idempotent in the signer anyway.
- **Range ending today.** Unchanged and on purpose: `--expect-to` for a day that is not over cannot be authenticated, because no signature can vouch for entries made after it
  (exit 10). The honest flow is to export a day after it ended; the fresh head is then signed after the range ended. Accepting an open range would let an exporter cut a bundle at an old head
  and hide the hours after it, which is what the check exists to catch.
- **Amended records.** `chainproof.Export` finds the newest entry that supersedes an entry of the bundle; if it lies beyond the end, the end moves on to the first signed head at or
  after it (else the chain's end), repeating until nothing points past the end, bounded by the entry limit. The verifier is unchanged: `superseded` with a `next_seq` beyond the bundle is still
  exit 8 (a bundle cut back, or a label nothing proves; the attacker tests of D-073 stand, plus `TestForgedSupersededLabelStillExits8`). Cost: a record amended much later pulls the bundle
  to a later head; past the entry limit it stops extending and the records stay unverified instead of failing the export.
- **Online states.** The response gains `summary: {state, tone, message}`: `valid_pinned`, `unverified_trust`, `unsigned_tail` (also `unsigned` and `stale`), `unverified_records`, `no_entries`, `broken`
  (also `bundle_invalid`). `valid` is `true` only for a pinned pass, `false` only for `broken`, `null` for everything else (D-073 kept `null` for "not shown to the caller"; it now also
  means "not proven yet"). `status` stays the raw verifier status. No web page shows the check today; the contract is in `docs/api.md`.
- **Export audit.** Table `export_audit` (append-only by trigger like `audit_log`): realm, site, actor (user name, or `system:scheduler`), kind (`bundle`, `proof_pack`), range, bytes, result
  (`ok`, `too_large`, `failed`), signing outcome, short detail; no record content. Written for every bundle and proof pack, including the stored copy read and the scheduled keep, and for
  refused or failed ones. Fail closed: if the row cannot be written the file is not sent. `GET /sites/:id/chain/exports` (admin, supervisor, the site's realm; other realm 404, hr and
  client-readonly 403). Not tamper-proof against the database owner, and it does not follow the file after download.
- **Review changes (same PR).** (1) Requests turned away at the gate (`verify_busy`: slot or per-user rate limit) are not audited, on both the bundle and the proof-pack path: the table is append-only, so
  an unaudited loop of rejected calls would otherwise fill it for good; real attempts and real failures (too large, failed) are. (2) Real scale of the scheduler's rows: the open copy is refreshed in the first ten minutes of every hour
  while no signed copy exists, about 24 rows a day and 720 a month per site if each refresh were audited, with no retention. Decision: the job audits only the final kept copy (once per site and month) and its failures (at most one a day per
  site), as `kind scheduled`, actor `system`; the hourly refresh is not recorded. The list leaves `scheduled` rows out unless `kind=scheduled` or `include_system=true`, and takes `actor` and `kind` filters. Migration 015 was changed
  for this before it was merged (kind `scheduled`). (3) The signer's own refusal text no longer goes into the manifest, the verifier output or the audit: reasons are fixed codes (`signer_unreachable`, `signer_refused`, `signer_unconfigured`,
  `signer_error`); the raw text is in the server log only. (4) An unsigned tail after a reused head says so. (5) A failure of the signer is remembered for 5 s (all sites for an outage, the site for a refusal), so a dead signer holds an export slot
  for its timeout once, not on every export. (6) Tests of the amended record and the forged label also run with `--expect-from/--expect-to` and with an anchor, and the extension stopping at the entry limit is tested.
- **Known, later.** A site-limited admin (`sites` claim) reads the audit of the sites they may see only (via `siteFor`); a web page for the audit; Prometheus alert on `signing != signed` rates; the reuse window is per process, not shared between API replicas; 

### D-076 - Web typography: IBM Plex Sans + Mono (TAQ-44)
- **Date:** 2026-12-01 · **Status:** Accepted. Supersedes the Inter choice in the design-system entry (2026-10-09), web only (the tablet app keeps its own font).
- Body text is IBM Plex Sans (400/500/600/700), figures, IDs and timestamps use IBM Plex Mono (400/500/600) through the `.num` class. Both are self-hosted
  from `@fontsource/ibm-plex-*`, latin subset only, so they load offline from the bundle. Table cells use `tabular-nums` so columns align. Inter and the `cv11`/`ss01` features are gone.

### D-077 - Signer and chain hardening (TAQ-57, PR A)
- Status: accepted 2026-12-01. Follows D-071 (signer, roles) and D-075. Migration 016. No change to the verifier, the exit codes or the signer's refusal rules (one new warning line in `signer verify`, below).
- **High-water file.** Every line after the first carries `prev`, the sha256 of the previous accepted line; the first carries none. There is no "unlinked prefix": a file whose links were stripped, or a line
  that was removed, changed or reordered, is a hard error at load (the signer will not start). Files from before this change (no links) are refused the same way: recover as in the runbook (the signer was
  not yet in service when this was written; the database still holds every head). Every head is also checked against the keyring on load (`signer.Authenticate`): a line whose key is unknown or whose
  signature does not verify is **set aside** (logged, left in the file, not counted as a signed head, not exported, not restored) and does not stop the signer, so a writer of the volume cannot inject a high fake
  head to block signing. The next real line links to the last accepted line, so honest lines before and after a set-aside line keep loading across restarts. Garbage that is not JSON is a hard error (loud
  damage, not a plausible head).
- **Not detectable by the link, stated plainly:** deleting the newest lines (tail truncation), replacing the file with an older valid copy (replay), and any change by someone who also holds the key or writes
  `signed_heads` and `keyring`. Host root plus the signer volume still wins: it can edit the file to wedge the signer (a hard error at start), replay an old file, or rewrite the tail. What stays: the database
  still refuses a lower or different head (`signed_heads` and the trigger), and a copy taken off the box (`signer export`, TAQ-22) cannot be changed afterwards. This raises the bar, it does not remove the host.
- **Set-aside lines are an alert, not a log line.** `signer run` re-reads the file every tick (`CheckState`, read-only). `/health` (and so the container health) turns red when a line appears that this signer did
  not write while it runs (restarting acknowledges the lines found at start, which are logged then), when the file can no longer be read, or when set-aside lines of a site that has a chain are signed by a key the
  keyring lacks (an owner who wiped `signed_heads` and the keyring: `ErrHeadsLost` cannot fire then). The body names the problem. No Prometheus metric: the signer has no metrics endpoint.
- **Read-only means read-only.** `signer verify`, `export` and `restore-heads` never write the file. A half-written last line is ignored in memory and `Append` refuses until `signer run`
  starts (`Signer.Startup`: authenticate, cut the torn tail, check the key against the keyring). `New` no longer reads the file; first use loads it (read-only). `signer verify` now fails
  when the file cannot be read (before, it silently verified without it) and, as before, when the file holds a line that is not a head the keyring knows (forged: non-zero exit with the line named).
- **Keyring retirement.** A key is retired only by a successor the verifier trusts (a valid rotation from a trusted key, or a pinned new epoch). A junk or backdated self-signed `new_epoch`
  row can no longer retire real keys and stop every head from verifying. **Consequence, plainly: an unpinned `new_epoch` no longer retires the old key for that client.** After a key compromise the old key
  keeps verifying NEW heads (anyone holding it can sign them) until the client pins the new epoch's key; only then is the old key retired for that client. So the compromise steps are: new epoch, then every
  client pins the new fingerprint (runbook), and until they have, treat nothing signed after the leak as evidence. `signer verify` prints `WARNING: untrusted new_epoch present ...` (stderr, exit code unchanged) while
  an unpinned epoch exists; the online endpoint and `garda-verify` do not show it yet (follow-up).
- **Roles (migration 016).** `sp_runtime` loses UPDATE, DELETE and TRUNCATE on `flag_reviews` and `export_audit`; the app only inserts (`ON CONFLICT DO NOTHING`) and reads them.
  The triggers stay (they bind the owner). `garda_apply_role_grants()` is replaced, so `make db-roles` applies the same. `audit_log` is left as is (not in scope here).
- **Not done / known.** A volume restored from an older snapshot has no memory of the newest heads (the database still has them and still refuses lower or different heads); the signer does
  not backfill the file from the database. Tests: forged high head, junk keyring row, link stripping, torn line, older snapshot, two sites with one lost, quiet-site repair after a restart, hard error then recovery,
  a set-aside line in the middle across restarts, a line forged while running, a wiped keyring.


### D-078 - Web: Evidence block in record detail (TAQ-48)
- **Date:** 2026-12-02 · **Status:** Accepted.
- `components/ui/Evidence` shows a record's reference (mono, with copy), time, device, GPS and plausibility flags inline, open by default, in the incident, patrol session and attendance (history) drawers. `FlagBadges` stay in table rows.
- The API has no per-record hash or verified state yet (hashes live in the chain, D-073), so the block shows the record ID and draws the "Verified" seal only when a caller passes `verified`. No drawer does today; wire it when the API exposes a per-record proof, never from the client.

### D-079 - Retention batches, proof pack limits, export log page (TAQ-57, PR B)
- Status: accepted 2026-12-02. No migration.
- **Retention.** `ClearAttendanceGPS` and `ClearScanGPS` pick and chain records ordered by site and handle 200 per transaction (500 batches per run, the same ~100k rows), so a site's chain head lock, held until commit, is held for a fraction of a second and sites are locked one after the other in one order. Notification and push clearing (no chain) keep 5000.
- **`record_chain.created_at` is not monotonic in `seq`.** `chain_append` takes the time before it waits for the head lock, so under concurrent writers a later `seq` can carry an earlier `created_at`. Left as is: the entry hash binds both, the verifier and the signer order by `seq`, and exports select by `created_at` range, which is why a bundle also runs on to the entries that amend its records (D-075). Do not use `created_at` order as chain order.
- **Proof pack.** The whole read (bundle and figures) has a deadline (endpoint: the export timeout; job: 5 min) on top of the per-statement timeout, and the PDF is rendered after the snapshot is released. A deadline counts as a timeout (`verify_too_large` / `not_proven`). Write-once of the final copy is tested against a real MinIO-compatible server (CI starts the stack's pinned image; skipped without `MINIO_TEST_ENDPOINT`), versioned bucket and a race included. A signed final copy is not replaced or shadowed by a later unsigned run (tested).
- **Export log page.** Reports > Export log (admin, supervisor; same capability as the proof pack) lists `GET /sites/:id/chain/exports`. Only `signed` is quiet; `reused` (a head signed a moment before) and `stored` (a read of the kept copy) are explained; `unreachable`, `refused`, `not_configured` and an empty value are warnings, with a notice above the table. The system's own rows are hidden unless asked for.
- **Signer follow-ups (D-077).** `CheckState` sends one query for all sites named by unknown-key lines, so a writer of the volume cannot make the tick cost grow with the number of forged lines.
- **Flaky `TestSignedQRCodes`.** Web responses carry a fresh windowed payload every time (`DecorateQR`); the test compared the text with the one from creation, which only matched inside the same second (about 10 percent of runs failed). It now checks the version and that the text verifies for the checkpoint, and counts only the audit rows it caused.
- **Review fixes (#87).** The whole-read deadline of the endpoint is twice the export timeout (bundle and figures can each use the statement timeout); the job keeps 5 min against 2. A pack made now with a status other than `signed` also downloads as `.open.pdf`. The export log's warning counts the rows of the page shown (the newest 50). A database error while `CheckState` looks up the sites of set-aside lines is returned and turns the health red (it no longer counts as "no known site"). The retention UPDATEs re-check that GPS is still to be cleared, so two overlapping runs chain each record once (tested); a row-lock conflict between two overlapping runs can still make Postgres abort one of them, and the next tick retries.
- **Untrusted `new_epoch` is shown only by `signer verify`.** The online check (`/chain/verify`) and `garda-verify` do not yet warn that an unpinned new epoch is present, so until a client pins the new key they do not tell it that the old key is not treated as retired (D-077). Follow-up.

### D-080 - UI terminology glossary with enforced banned words (TAQ-54)
- **Date:** 2026-12-02 · **Status:** Accepted.
- `docs/glossary.md` fixes one word per thing (Satpam, Lokasi vs Posisi GPS, Tablet vs Perangkat, kesalahan, Kirim/Perbarui, menit, email; no Silakan, no exclamation marks). A vitest over `web/src/i18n/*.id.ts|*.en.ts` and a Dart test over `mobile/lib/l10n/*.dart` fail on the banned words.
- Existing violations (199 web, 18 mobile) are in a shrinking allowlist in each test so CI stays green; new ones fail, and so does an allowlist entry that is already fixed. TAQ-55 fixes the copy and removes the allowlists. Keys are never renamed. (D-079 was left free for PR #87.)

### D-081 - Web: theme toggle, token surfaces, flipping status palettes (TAQ-59)
- Status: accepted 2026-12-02. Web only, no API change.
- **Toggle.** `components/ThemeToggle.tsx` in the header (one icon button, visible at 360 px) cycles system, light, dark. The choice is `localStorage` `sp.theme` (`light` | `dark`; absent = follow the system), read and written through `lib/storage.ts` (try/catch, so a blocked storage just means "not remembered"). `lib/theme.ts` sets `.dark` and `color-scheme` on `<html>`, and follows the OS while the choice is "system".
- **No flash.** `public/theme-init.js` is loaded synchronously in `<head>` (a file, not an inline script, so the production CSP stays `script-src 'self'`) and sets the class before first paint. Keep it in sync with `lib/theme.ts`.
- **Surfaces are tokens.** `bg-white` became `bg-surface`; `text-white` on an ink button became `text-action-fg`; selected chips are `bg-action text-action-fg`; the danger button and critical marks use `bg-sos`. `lib/surfaces.test.ts` fails on a hard-coded white/black utility or a hex colour in `components/`, `pages/` and `bootstrap/`, except for an explicit allowlist with a reason per file (the always-dark ink shell, the red SOS banner, floor-plan markers, chart fallbacks).
- **Always-dark areas.** `.keep-light` re-declares the light tokens for an element, so the ink sidebar, demo bar, hero cards and floor-plan markers keep their light-on-ink colours in dark mode.
- **Status palettes flip.** Tailwind's own `red`, `amber`, `emerald`, `orange`, `violet`, `indigo`, `sky`, `teal`, `cyan`, `rose` and `green` now read variables (`tailwind.config.ts`): in dark, 50/100/200/300 become 950/900/800/700 and 600/700/800/900/950 become 400/300/200/100/50; 400 and 500 (dots, bars) stay. Solid fills at 600 or darker must use a token (`bg-sos`, `bg-ok`) or `keep-light`.
- **Checks.** The contrast table in `web/DESIGN.md` (enforced by `tokens.test.ts`) covers both palettes; the e2e smoke now runs axe on the admin pages with the dark theme forced (`openAs(..., 'dark')`).
- **Not done.** The status palette flip is checked by axe on the demo pages only; colours that appear only in states the demo does not reach (rare error banners, print views) were not seen in dark. Print and PDF output are unaffected (they do not use the app palette).

### D-082 - Copy fixes of the UI text review (TAQ-55)
- **Date:** 2026-12-02 · **Status:** Accepted. Applies D-080.
- Indonesian text says "Satpam" for guard everywhere (web dictionaries, error codes, tablet strings); "NIK/ID" became "ID karyawan" (NIK is a national ID number); no "Terima kasih!" or "Semua siap!"; "Panduan setup" is "Panduan pengaturan"; "Swafoto" is "foto selfie"; the tablet sign-out is "Keluar"; upload wording is "mengirim data", download is "diperbarui".
- Plain language first: `kc_unavailable`, the SMTP/DNS errors and `login.notDevice` say what to do first and put the technical cause after "Detail teknis:" in the same string (a collapsible UI element was not built). The tablet completion text is "Patroli selesai. {n} dari {m} titik terverifikasi." Keys and ids are unchanged. The allowlists of the glossary tests are now empty and no tablet string is longer than 140 characters.

### D-083 - Mobile theme: Buku Jaga tokens as a ThemeExtension, light and dark (TAQ-51)
- **Tokens.** `mobile/lib/theme/app_theme.dart` holds the TAQ-42 palette (same values as the web tokens) as `BukuColors`, a `ThemeExtension` registered on both `AppTheme.light()` and `AppTheme.dark()`; widgets read it with `context.buku`. No `ColorScheme.fromSeed`. `MaterialApp` gets `darkTheme` and `themeMode: system`; there is no in-app toggle.
- **Type and shape.** IBM Plex Sans (UI) and IBM Plex Mono (`BukuText.mono`: hash, time, GPS, counts, tabular figures) replace Inter (OFL text in `assets/fonts/OFL-IBMPlex.txt`). Body 16, captions 14; radius 6 (inputs, buttons, chips) and 10 (cards, dialogs); flat cards, 1 px border, no shadow; ink filled buttons (paper in dark); buttons and icon buttons at least 56 dp high.
- **Legacy `AppColors`.** Kept as light-only constants with the new values so screens not yet migrated compile and look right in the light theme. They do not follow dark mode: until a screen moves to `context.buku` (TAQ-52 shared widgets, TAQ-53 home/patrol/scan/PIN, the rest in a follow-up), it can show light-on-dark mismatches when the tablet is in dark mode.
- **Tested.** `mobile/test/theme_test.dart`: palette values, wiring, fonts, sizes, radii, 4.5:1 for text, status and SOS pairs in both themes.

### D-084 - Mobile shared widgets and icons: one Lucide set, flat widgets, text sync row (TAQ-52)
- **Icons.** One set: Lucide outline, weight 300 (about 1.5 stroke), package `lucide_icons_flutter` (pinned in `pubspec.yaml`), used only through `AppIcons` (`mobile/lib/theme/app_icons.dart`). Material `Icons.*` (filled and rounded) are gone from `lib/`; a test fails on any new one.
- **Flat widgets.** `SectionCard` is radius 10 with a 1 px token border and no shadow; `Pill` is radius 6 with the muted status pair of the active theme and always a word plus a dot or icon; `IconTile` is a plain icon without a tinted square; `ChoiceRow` chips are radius 6, ink when selected. `statusTone()` maps the old light-only `AppColors` status constants to the active theme's tokens, so screens that still pass them follow dark mode until they move to `context.buku`.
- **Brand.** `BrandMark` is drawn in code (single-colour seal, mono G), no image, no gradient, no shadow; `assets/brand/icon.png` is removed. `BrandBackdrop` is a flat ink panel (dark in both themes).
- **Sync.** `SyncIndicator` is a text row (icon, a word, mono `HH:mm` of the last successful send), at least 56 dp tall; colour only tints the icon. Outbox behaviour is unchanged.
- **SOS.** `SosButton` is a flat `sos` circle, at least 64 dp (`kSosMinSize`), white on `sos` at 4.5:1 in both themes, still press and hold for 2 s. `SosDeliveryBanner` stays one compact line (two lines at most) on any width; delivered state uses the ok pair, not white on green.

### D-085 - Mobile screens: one main action, ledger of today, scan success with evidence line (TAQ-53)
- **Home.** One large ink button ("Mulai patroli", or "Lanjutkan patroli" with the route name while one runs), then the next due patrol, the shift card, a ledger of today's checkpoint entries (mono time, checkpoint, QR or manual icon; read from the running patrol on the tablet, so it works offline) and the three report actions as plain rows. The SOS alert card is one compact row, with "+n" for more alerts.
- **Scan success.** After a scan or a manual check-in a non-modal bottom sheet (closes itself after 6 s or with Lanjut; SOS and the finish prompt stay reachable) shows `ScanSuccessPanel`: a check that draws once in 200 ms, the checkpoint name, then one mono line `HH:mm:ss · lat, lng · Kode lokal xxxxxxxx` ("Local ref" in English). With system reduced motion the finished check shows at once. The scanner still only returns the checkpoint (plus the GPS fix and scanned text it already had); scanning, matching and the signed QR window (D-072) are unchanged.
- **The short code is local.** `scanRef` is the first 8 hex of SHA-256 over the scanned text and the scan time, computed on the tablet. It lets a guard tell scans apart; it is not the server's chain hash (D-078 has no per-record hash in the API). Manual check-ins show "GPS belum ada" and "Dicatat manual", no code.
- **Lock screen.** Message colours come from tokens (`danger`, `warn`, `sosFg`); a supervisor is marked by an icon and the word, not by colour; `pin_screen_test.dart` checks 4.5:1 in both themes. The due-patrol card re-evaluates overdue every 30 s.
- **Dark mode.** The patrol, manual check-in and PIN screens now read `context.buku` instead of the light-only `AppColors`; the PIN screen is plain paper (no navy backdrop). Segment and marker colours come from `statusColor(BukuColors, status)`. Setup and a few report screens still use `AppColors` (follow-up).

### D-086 - Per-record chain check in the Evidence block (TAQ-60)
- **Date:** 2026-12-07 · **Status:** Accepted. Fills the gap D-078 left (no per-record hash or state in the API) and supersedes its `verified` seal, which is removed. No migration; chain writing, signing, the verifier and its exit codes are unchanged (`signer.Trust` gained a read-only `Trusted` method).
- **API.** `GET /attendance/:id/chain`, `/patrol/scans/:id/chain`, `/incidents/:id/chain` (incident plus amendments): entry hash, seq, chained time and a state `signed`, `unsigned`, `mismatch`, `no_entry` or `not_checked` (contract in docs/api.md). Roles and site scope equal those of the record's view: attendance as its history (admin, supervisor, hr), scans and incidents as theirs (admin, supervisor, client-readonly). No tablet access.
- **Check.** `chainproof.CheckRecords`, one repeatable-read snapshot: live record hash against the newest entry, the entry against its own hash, the link to the entry before, then every link up to the first signed head at or after it (a signature covers an older entry only through those links), and that head's signature and hash. With no such head, the links up to the chain's end.
- **Rollback.** Also, once per request: no entry after the oldest checked one is missing (`count(seq > e.seq) = tip - e.seq`), the chain's end holds, and the newest signed head (signature, seq, hash) still matches the chain. So deleting a later entry and putting the old values back reads `mismatch`. The count is an index scan over the site's later entries.
- **Does not detect**, compared with a full verify: damage before the previous entry, a deleted amendment, a rollback of entries that no head ever signed when the chain's end is moved back with them, records the caller never opens. A change written through `chain_append` is a new matching entry (D-071 "does not buy"); the block shows "entries for this record: N" so it is visible that the record was chained again.
- **Keys and pin.** `CHAIN_KEY_PINS` (server configuration, outside the database). Without it the keyring is trusted on first use, so a database owner who replaces keyring and heads would read the same: the answer says `trust: unverified_trust` and the UI "signed (key not pinned)" (as D-073(5) does with `valid: null`). With it, only keys reached from a pin count, and **every pin must be a trusted key in the keyring, else `not_checked`** (removing the `new_epoch` row must not bring the old key back); a malformed pin reads the same and stops neither the API nor the worker. Limit: with the old key still pinned, its holder can backdate `signed_at` to before the new epoch and that head reads `signed` (as in D-077). **A new epoch whose key is not pinned makes heads of earlier epochs `not_checked`**, with or without other pins: D-077 leaves the old key unretired until the new one is pinned, and it may be the compromised key, so it must not read `signed` here. (A junk `new_epoch` row can only take success away.) A bad signature under a trusted key is `mismatch`.
- **Cost.** One running and 30 a minute per user, 4 slots, one 10 s deadline per request; the keyring is read once and each entry once, at most 20 000 links per request (`too_far`).
- **Wording.** The server judges its own data, so no state is called "Verified"/"Terverifikasi" and `signed` is styled neutral, pinned or not; the block always says that independent proof needs the proof pack or `garda-verify` with your own key fingerprint. A mismatch is an alert in the error style. A failed request shows "not checked"; a reopened drawer shows "checking", never the earlier answer, and the check time is shown.
- **Web.** The session itself is not a chained record: each scanned checkpoint in the patrol drawer has its own "Evidence" toggle, loaded on open.

### D-087 - Warn about an unpinned new signing key (TAQ-62)
- Status: accepted 2026-12-07. Closes the follow-up of D-077. No migration, no change to the trust rules, results or exit codes.
- `chainproof.Verify` reports every `new_epoch` entry the caller did not pin, in new fields `key_warnings` and `unpinned_keys`, apart from `warnings`.
  `garda-verify` prints them on stderr and after any result (also a broken one); the online check adds `summary.warning` = `unpinned_new_key` and
  `summary.warning_message` (English, like `summary.message`). The web does not show the online check, so it has nothing to translate yet.
- The warning is raised for a forged self-signed row too: the verifier cannot tell it from a real new epoch. The text therefore says to confirm the
  fingerprint out of band before pinning it.
- A bundle's keyring is untrusted text, so a key id that is not a fingerprint is quoted before it is printed (also in `signer verify`).
- "Pinned" here is the caller's own `pin=` / `--pin`. The server's `CHAIN_KEY_PINS` (D-086) feeds only the per-record check, so the online check can warn
  about a key the server has pinned: the server's configuration is not the client's pin.
- Not done: the monthly proof pack does not show the warning.

### D-088 - SOS banner: latest arrival first, arrivals always in view (TAQ-61)
- Status: accepted 2026-12-07. Display only: no change to polling, sound, acknowledgement or the API.
- The compact banner shows 2 rows on a phone and 5 on desktop; the rest sit behind "+N".
- Rows are ordered by `received_at`, not `fired_at`: an SOS synced late from an offline tablet has an old time but is new to the control room.
- When more alerts arrive at once than the collapsed rows hold, the banner opens; an expanded list scrolls back to the top on any arrival.
  The first load stays collapsed. Every alert of a poll is announced to screen readers, not only the first.

### D-089 - The unpinned new-key warning in the proof pack and the web (TAQ-64)
- Status: accepted 2026-12-07. Closes the "not done" of D-087. No migration; statuses, verify results and exit codes unchanged.
- The pack prints the D-087 warning (EN/ID) on its first page, from the same `Verify` run that gives its status. The server passes no pins
  (`CHAIN_KEY_PINS` is not the client's pin), so every pack made after a new epoch warns, also for a reader who pinned the key.
- The download sends `X-Proofpack-Unpinned-Keys`; a kept copy stores it as object metadata. The list is cut at 5 ids of 80 characters.
- No web page shows the online check, so the web notice is on Reports -> Proof pack, after a download.
- A copy kept before this change has no warning, and a final copy is never rewritten.

### D-090 - Mobile dark mode: setup and report screens (TAQ-63)
- Status: accepted 2026-12-07. Closes the follow-up of D-085 for `mobile/lib/features/setup/` and `features/incident/`. Display only.
- Those screens read `context.buku`. The onboarding brand panel is ink in both themes, so what sits on it uses `BukuColors.dark`.
- Severity: low = muted, medium = warn, high = overdue, critical = danger. High and critical show the escalation note in that status pair.
- The dialogs the setup screens open (supervisor approval, sign-out confirm, blocked by queued data) follow too. The last two moved from
  `device_info_screen.dart` to `features/device/sign_out.dart`; the supervisor picker is a `ChoiceRow` (a bare `ChoiceChip` was unreadable when selected).
- `test/screen_colors_test.dart` fails on `AppColors`, `BukuColors.light`, a colour literal or a Material `Colors.*` (except transparent) in
  `features/setup`, `features/incident`, `features/auth`, `shared/widgets` and `sign_out.dart`; deliberate lines are listed in the test. It also
  renders the screens and dialogs in light and dark: text at least 4.5:1, icons 3:1, disabled buttons exempt.
- Not done (follow-up): clock-in, outbox, SOS alerts and tablet info still use `AppColors`.

### D-091 - Web toolchain on Node 24 LTS (TAQ-40)
- **Date:** 2026-12-08 · **Status:** Accepted
- The web app builds and tests on Node 24 LTS: `ci-web.yml`, the builder stage
  of `web/Dockerfile` and `@types/node` move together. The runtime image is
  still nginx; no Node runs in production.

### D-092 - Incident photos by kind; no audit log for site-limited users (TAQ-25, design PR 0)
- Status: accepted 2026-12-08. No migration.
- `POST /incidents` accepts only `incident` photo keys of the tablet's site (400 `invalid_object_key`). `GET /incidents/:id` and its PDF
  also leave out other keys, because rows stored before are hash chained and stay as they are. List and report rows still carry and count
  the stored keys; `GET /media/url` checks the role by kind, so a key alone opens nothing.
- `GET /audit` answers 403 `audit_site_limited` to a user with a `sites` claim: audit rows have no site.

### D-093 - Web app on React 19 (TAQ-40)
- **Date:** 2026-12-08 · **Status:** Accepted
- `react`, `react-dom` and their types move to 19.3. `recharts` moves to 2.15.4,
  because 2.12.7 does not accept React 19. Recharts 3 is a separate upgrade.
- `overrides` gives recharts the `react-is` of our React version (`$react`).
  With `react-is` 18, a series wrapped in a fragment is silently not drawn.
- `vite.config.ts` lists `react-dom/client` in the `react` chunk. React 19 keeps
  the renderer in that module; without the entry it lands in the app chunk.
- `forwardRef` and `Context.Provider` stay. Both still work in React 19.
- No API, schema or behaviour change.

### D-094 - One access scope for web callers; every route classified (TAQ-25, design PR 1)
- Status: accepted 2026-12-08. No migration, no behaviour or API change.
- `model.Scope` (`Principal.Scope()`) is what a web caller may see: its realm, narrowed by the `sites` claim. `siteFor`, the tablet
  checks, user and tablet-account visibility, `/audit` and the site, guard and tablet lists use it. A handler must not decide access by
  comparing realms or reading the claim itself. `p.Realm` stays where it is identity, a write, Keycloak administration or the caller's own
  push data; the push audience snapshot changes with enforcement (design PR 3).
- `ListDevicesByRealm` stays, without a site scope, to match tablet accounts: with one, an account linked to another site's tablet would
  look unassigned and become visible.
- `TestRouteMatrix` fails on a route of `handler.Mount` that is not listed as scoped, list, own-data, platform or public. Today's tenants
  are two realms and a sites claim; the later TAQ-25 steps add client companies to it.
- Addendum to D-092: for rows stored before it, the `incident` object of `GET /incidents/:id` also still carries the stored keys, like
  list and report rows. No photo is served for them.

### D-095 - Web build on Vite 8 (TAQ-40)
- **Date:** 2026-12-08 · **Status:** Accepted
- `vite` moves to 8.4 and `@vitejs/plugin-react` to 6.3. Vitest 4.1 already
  supports Vite 8 and stays. Rolldown and Oxc replace Rollup and esbuild, so
  `allowScripts` drops esbuild.
- Vite 8 has no object form of `manualChunks`. The same three chunks (`react`,
  `charts`, `vendor`) are `build.rolldownOptions.output.codeSplitting` groups
  that match whole packages.
- CI runs `web/scripts/check-build.mjs` after the build: the libraries are in
  their chunks, `index.html` does not load `charts`, and the CSS has no media
  query range syntax.
- The browser floor does not move. `build.target` keeps what Vite 7 built for
  (Chrome/Edge 107, Firefox 104, Safari/iOS 16.0); Vite 8's default is higher
  (111, 114, 16.4). Raising it is a separate decision.
- CSS is minified by Lightning CSS.
- No API, schema or behaviour change.

### D-096 - One-command installer for Ubuntu (TAQ-35)
- **Date:** 2026-12-08 · **Status:** Accepted
- `install.sh` at the repository root is a wrapper: host checks, missing packages
  and Docker, clone, then `make env`, `certs`, `preflight`, `up` and health checks.
  The make targets stay the way to operate the stack.
- It never overwrites: `.env` and the certificate are created only when absent, the
  source tree is never updated, and it refuses data volumes without their `.env`
  or a stack that runs from another directory. A re-run dumps the databases first
  if they are running.
- Only a tree with GARDA's Makefile is run as root. The documented command pins the
  script and the source to one tag or commit (`--ref`).
- `backup-db.sh` neither counts nor rotates the sets labelled `install-rerun`, so
  retrying a run cannot delete a pre-deploy dump.
- The off-site repository is bind-mounted with `rslave` propagation, so a disk or
  NAS mounted after the start receives the copies. `docker-compose.local.yml`
  drops it for Docker Desktop.
- It builds the images on the server (`VERSION=dev`), because there is no published
  release yet. Upgrades stay `deploy.sh` (runbook §7).
- It installs Docker only when there is none, and does not change the firewall.
- No appliance image: it would need its own build, update and secret-reset story.
- Not decided here (owner): domain and certificate handling, licence, which
  distributions and server sizes are supported. The installer takes `--host`, uses
  the private CA, and warns outside Ubuntu 24.04 x86_64.

### D-097 - Client companies: schema, VENDOR_REALM, grouping of sites (TAQ-25, design PR 2)
- Status: accepted 2026-12-08. Migration 017 (with down script). Builds `docs/design-taq-25-multi-client.md`; **no access rule changes**.
- `client_orgs`, `sites.client_org_id`, `push_users.client_org_id` / `all_client_sites` (written from design PR 3 on). No record, chain
  or signed table changes; a test applies 017 and its down script to signed data and compares them byte for byte.
- `VENDOR_REALM` (empty = off). The API refuses to start unless it is in `KEYCLOAK_REALMS` and `PLATFORM_ADMIN_REALMS` is exactly it;
  `preflight.sh` mirrors both. The worker only logs the mistake, so a config typo never stops SOS delivery by itself. When it equals a
  client's `home_realm`, it counts as unset.
- Stored data that breaks the rules is logged, counted in `sp_tenancy_errors` (alert `TenancyDataInconsistent`), never fatal.
- `/clients` (list, preview, create, rename) and `PUT /sites/:id/client` are for vendor admins without a `sites` claim. A new site gets
  the client whose own realm it is in. A client once set cannot be changed or cleared while any table with a `site_id` has a row of the
  site (owner choice D, default "refuse"); the tables are read from the catalog.
- Added to the design: `GET /clients/preview?home_realm=`, so the effect of a home realm is visible before the irreversible create.
- Rollback across a migration no longer restores the pre-deploy dump (it loses newer records and signed heads, D-071): run the down
  script and set `schema_migrations.version`. Runbook §7 and the `deploy.sh` failure message say so.

### D-098 - Client companies: access enforcement (TAQ-25, design PR 3)
- Status: accepted 2026-12-08. No migration. Takes effect only with `VENDOR_REALM` or a `client_org` claim (no product path issues
  the claim yet), a client with its own realm, or a deactivated client.
- The access table of the design section 2 is resolved once per request into the `Scope` of D-094; a failed read fails the request.
  The principal drops every role but `client-readonly` when the token carries `client_org`. `GET /me` returns the effective values.
- Push targets are filtered by the same table in SQL when sending, against current client data, so an old snapshot cannot cross
  clients. "Nothing" is stored as `sites = '{}'`, `all_client_sites = false`. `all_client_sites` is true for a `by-client` user of an
  active client of their realm even before it has a site, and false for another realm's client. The push SQL has no realm check
  of its own on that flag: design PR 4, which sends across realms, must not rely on it alone.
- `GET /clients/preview` refuses a realm exactly as `POST /clients` does.
- A client is deactivated only after all its sites, and only with no active tablet or future shift on any of them: D-060 checks
  that when a site is deactivated, but a deactivated site can still be given both afterwards (found in review). The writers check
  the client inside their own transaction, holding its row, so a concurrent request cannot slip one in. Then 409 `client_inactive` refuses new or reactivated sites, assignment, tablet
  assignment and new shifts or templates; revoking tablets and disabling templates stay possible.
- Added to the design's list of refusals: `PUT /shifts/:id`, an update that leaves a template active, and `PUT /sites/:id/client`
  into an inactive client.
- The shift generator skips every deactivated site, not only those of inactive clients.
- Vendor staff still see only their own realm; seeing every client is design PR 4 (owner choices C and G).

### D-099 - Operator status view and restore drill (TAQ-37, part 1)
- **Date:** 2026-12-08 · **Status:** Accepted
- `GET /system/status` and *Settings → System status* are **`platform-admin` only**
  (`PLATFORM_ADMIN_REALMS`, D-032): version and backups concern the whole install, so a
  client company's `admin` gets 403. They read only. No migration.
- Running version = the image tag Compose runs (`APP_VERSION=${VERSION}`). `dev` builds
  report no version; the update state is then unknown.
- Newest release = highest `vX.Y.Z` tag of the repository, asked from `api.github.com`
  only when the page is opened (cached 6 h, 10 min after a failure), sending nothing
  about the install. `UPDATE_CHECK_URL=off` disables it, another URL replaces it.
- The off-site result is read from the metrics file of `backup-offsite` (volume
  `offsite-status`, read-only in the API), so it needs no Prometheus. Anything that
  cannot be known is shown as unknown, never as fine.
- `make restore-drill` restores the newest off-site dumps into a throwaway PostgreSQL;
  CI runs it on the full stack. It fails on a dump older than 36 h, a failed count, an
  empty login database or too little free disk. The status page calls the monthly
  integrity check overdue after 35 days. The full drill now restores the signer key before the
  signer starts and leaves the worker and the off-site job out of rehearsals.
- Starting an update or restore from the web is **not** decided:
  [design-taq-37-update-restore.md](docs/design-taq-37-update-restore.md).

### D-100 - Per-client SLA and compliance scorecard (TAQ-28)
- **Date:** 2026-12-08 · **Status:** Accepted
- Measures reuse existing definitions (patrol completion, schedule compliance, attendance and
  on-time rate). The product had none for response time: it is the **median** minutes from the
  server receiving an SOS to its verified acknowledgement, shown with the number of alerts and of
  answered ones. Incidents have no response timestamp and are not measured.
- The response target is **not met** while any alert of the month is unanswered (an unverified
  acknowledgement does not answer it): the median alone would hide them.
- In WhatsApp the scorecard follows the recap, so message limits cut it before the guard lines.
- Targets are unset until an admin enters them. Migration 018 `sla_targets`: one row per client
  company, or per realm for sites without one (realm-per-client installs). They do not carry
  over when a realm's sites are later grouped into a client; enter them again.
- Only an admin without a `sites` limit sets targets, since they cover sites a limited one
  cannot see.
- The web scorecard adds up the sites of one client within the caller's `Scope`. The monthly
  e-mail holds **only the site it is sent for**: recipient rules are per site, and one
  recipient of a site must not receive another site's figures.
- Aggregates only, no guard names or employee IDs (design choice B is open).
- The Indonesian monthly recap now says "Satpam" instead of "Petugas".

### D-101 - Guided onboarding wizard (TAQ-36)
- **Date:** 2026-12-08 · **Status:** Accepted
- `/setup/wizard` (admin) leads through client company, location, patrol route, guard and PIN, tablet, QR print and a test patrol.
  The checklist at `/setup` stays and links to it, and the first-run Welcome screen starts it. Web only: no API or schema change.
- It opens the same dialogs as the normal screens and works on the location of the global selector.
- Progress is read from the server, so another browser resumes it. Only three things are kept in the browser: the client picked
  before the location exists, "set up a new location", and which QR sheets were sent to print.
- The client step shows only when `GET /clients` does not answer `clients_disabled` or `vendor_admin_required` (D-097). It can be
  skipped and creates clients without a home realm. A new location gets the client with `POST /sites` `client_org_id`; an existing
  one without a client can be put under one (`PUT /sites/:id/client`). When the step is absent the wizard says why and names the runbook.
- `VENDOR_REALM` is empty by default, so a default install has no client step, and enabling it needs the command line. The default
  is an owner choice and is not changed here.
- "Set up a new location" is dropped when the selector changes or a location appears, and the list is re-read before the create form.
- The tablet step does not move on by itself: the one-time tablet password is shown inside it.
- The test patrol is a completed session with at least one scan on an active route, made on the real tablet; the wizard polls for
  it and looks back 60 days. There is no simulated patrol: it would write records into the append-only chain.

### D-102 - A guard never has two shifts at once (TAQ-30)

Design: [docs/design-taq-30-rostering.md](docs/design-taq-30-rostering.md).

- `[start, end)` of one guard never overlaps, over all sites, compared as instants. Travel time
  between sites is not modelled.
- Enforced by a trigger on `shifts` (migration 019) under a per-guard transaction lock, not by an
  exclusion constraint, which could not be added to data that already overlaps. Old overlaps stay
  until edited.
- API: `409 shift_overlap`, which never says where the other shift is (an admin can still infer
  when a guard is busy). A one-off on a day a template will generate beyond the horizon is refused
  too. Two active templates of a guard may not collide. A template day that falls on a one-off shift is skipped and counted
  (`skipped_shifts`): the one-off is the deliberate exception.
- Moving a guard deactivates their templates and removes their future shifts without attendance at
  the site they leave; migration 019 does that once for earlier moves and keeps what it removed in
  `roster_cleanup`.
- A template day without a shift is shown on the template (`skipped_days`) and logged.

### D-103 - A guard on several sites (TAQ-30)

Design: [docs/design-taq-30-rostering.md](docs/design-taq-30-rostering.md). Follows TAQ-25 choice
G(1), answered by the owner on 2026-12-08.

- `guards.site_id` is the home site and manages the guard; `guard_sites` (migration 020) holds extra
  sites. Tablets of all of them accept the guard with the one PIN. Wire format unchanged, so old
  tablet apps work.
- Staff who see any of a guard's sites see the guard, narrowed to those; fields, PIN and placements
  need the home site (`403 guard_managed_elsewhere`).
- Placements stay inside the caller's `Scope`: a realm's own staff place within their realm, vendor
  staff (D-104) across realms. Employee IDs stay unique only in the realm of the home site, so a
  placement across realms can meet the same number there.
- Reports stay per site. No vendor-wide recap (TAQ-33). Two sites on one day are one guard-day at
  each.
- Removing a placement does what moving does (D-102). Both are refused with `409 guard_on_duty` while
  the guard is on a shift at the site being left.
- A removal never refuses a clock-in (with its selfie), a clock-out or an SOS from that site's
  tablet: `guard_sites.ended_at` remembers the site. Other queued records stay refused until the guard
  is placed again, within the 7-day limit.
- `POST` and `PUT /guards` take `site_ids`, so a move that keeps the old site is one request and loses
  no shift.

### D-104 - Vendor staff see every client (TAQ-25, design PR 4)
- **Date:** 2026-12-08 · **Status:** Accepted. No migration.
- Owner choices of `docs/design-taq-25-multi-client.md` section 8: C(2) `admin`, `supervisor` and `hr` of the vendor realm see every
  client, narrowed per person by `sites`; B(2) hide employee IDs from client users; I(2) OTP for client users; H(2) new clients live
  inside the vendor realm (changes PRD OQ-6 / FR-AUTH-06; existing realms stay); A, D, E, F, G as recommended. B and I are built in
  design PR 5.
- `Scope` has `AllRealms`, set only for staff of a usable `VENDOR_REALM` without a `client_org` claim. It takes effect with the
  deploy on any install that already has `VENDOR_REALM` set.
- A tablet is assigned only to a site of its own realm (409 `device_realm_mismatch`). Another realm's tablets without a site are for
  vendor admins not limited by `sites`.
- Push: from another realm only vendor staff are admitted to a site's audience, never a snapshot that names a client (closes the note
  in D-098). Events without a site reach unlimited vendor staff.
- A vendor admin naming a client with its own realm creates the site there. Employee IDs are unique in the realm of the guard's site.
  Staff who see both sites may move a guard between clients (choice G).
- The export log belongs to the site (site's realm, listed by site) and its actor is `realm/username`. An unlimited vendor admin
  reads the audit log of every realm; vendor changes to another realm's site are logged under the vendor realm.
- Found while building: the scorecard grouped sites without a client by "no client" alone; with several realms in scope it now also
  groups them by realm.

### D-105 - Proprietary licence, source-available
- **Date:** 2026-12-08 · **Status:** Accepted (owner); the wording is a draft for a lawyer to check
- The repository is public but not open source: [LICENSE](LICENSE) reserves all rights (English governs, Indonesian
  translation, law of the Republic of Indonesia). Using, deploying or copying needs prior written permission.
- `web/package.json` says `"license": "UNLICENSED"` and stays `private`; `mobile/pubspec.yaml` stays `publish_to: 'none'`.
- Third-party components keep their own licences and notices. A new dependency under GPL or AGPL must not be linked into
  the API/signer/verifier binaries, the web bundle or the tablet app.
- `install.sh` is unchanged: it checks no licence, permission is a matter of agreement.

### D-106 - Web: Night Watch · Graphite brand (v1.1) as a per-route example on Today and Patrol
- Status: Accepted 2026-12-16; supersedes TAQ-42 paper/ink spec for surfaces in the Graphite lane.
- **Palette ratified (2026-12-16, TAQ-42).** The shipped Graphite light-theme values are accepted (`.theme-graphite` in `web/src/index.css`, `BukuColors.graphiteLight` in `mobile/lib/theme/app_theme.dart`):
  - Headings: Archivo.
  - `sos` (critical): `#D92D30`.
  - `danger`: `#A4191F`.
  - `overdue-bg` (overdue tint): `#FAE6D8`.
- **Brand.** The brand moves to "Night Watch · Graphite" v1.1 (design repo `garda-design`: `brand.html`, `garda-tokens.css`): gray neutrals from the logo's Garda Slate `#353F51` with the blue pulled back, no accent colour (white on dark / graphite on light marks active and live), colour only for status, red `#D92D30` with white text for the SOS "Acknowledge", every corner sharp, a 55 degree cut on the one filled main action, Archivo for UI and headings, IBM Plex Mono for figures.
- **Example scope, not a full switch.** `src/lib/graphite.ts` lists the routes that use it (`/`, `/patrol`); `useGraphite()` in the Layout puts `theme-graphite` on `<html>` on those routes, so modals and popovers follow. `.theme-graphite` and `.dark .theme-graphite` in `src/index.css` re-declare the same token names as Buku Jaga, so components need no class changes; every other page keeps Buku Jaga. `tokens.test.ts` checks both Graphite themes against the same contrast table.
- **Shape and type.** Tailwind `borderRadius` and the `ink-*` shell colours read CSS variables (`--r-*`, `--ink-*`) whose defaults are the old values; Graphite sets the radii to 0 and the shell to graphite. Archivo is self-hosted as one latin variable file (`src/assets/fonts`, OFL), loaded by `@font-face`, used only inside `.theme-graphite`; the Plex-only import rule (TAQ-44) is unchanged.
- **Page details.** On Graphite routes: the sidebar shows the GARDA wordmark (`public/brand/garda-wordmark-frost.png`, from the brand repo) and a white active bar; each open SOS is a card docked above the page, built the same as the brand prototype: siren tile with a pulsing ring, "SOS · site", who and when, a running timer ("belum ditanggapi"), sound/notification icon buttons on the first card, an outlined "Buka peta" and the red cut-corner Acknowledge; its background is a red fade from the left over the 55 degree cut texture (an SVG tile). That fade is the one gradient in the app: `flat.test.tsx` and `tokens.test.ts` now allow it only inside `.sos-graphite`, and Buku Jaga pages keep the flat banner (TAQ-47); checkpoint progress is the Patrol Line (55 degree parallelogram nodes, on-time neutral, late/overdue/missed in status colours, the next checkpoint outlined); avatars use one neutral tone.
- **Today is compact.** For busy admins the page carries less text: a one-line title ("Hari ini" + date; no greeting, the site is in the picker), the setup step and the push hint as one-line strips with outlined buttons (the SOS Acknowledge stays the only filled button), action rows on one line, totals without their explanatory sentence, patrol cards as name · route, the Patrol Line and "3/6 · next", on-duty rows as name, clock-in time and status, recent incidents as type · location and severity, and a shorter weekly chart.
- **Next.** Roll out page by page by adding routes to `GRAPHITE_ROUTES`; when all pages are in, fold the Graphite values into `:root`/`.dark`, remove the scope and update `web/DESIGN.md`.

### D-107 - The off-site backup image ships no AGPL `mc`; rclone is built with two backends
- **Date:** 2026-12-08 · **Status:** Accepted; the licence reading below is not legal advice
- The image copied `mc` (AGPL-3.0) from `pgsty/mc` without its licence or any way to get the source. It now mirrors the buckets
  with `rclone sync`. No tag or release existed, so no released image carried `mc`.
- rclone (MIT) is compiled in the image build from `infra/backup-offsite/rclone/` with the `local` and `s3` backends only. The
  official rclone 1.76.0 binary also links `github.com/cloudsoda/sddl` under LGPL-3.0 (SMB support). The build fails if a linked
  module has no licence file or a GPL-family one. Two are MPL-2.0 (`hashicorp/go-cleanhttp`, `hashicorp/go-retryablehttp`),
  unmodified; the notice says where their source is.
- `/usr/share/licenses/` in the image holds `NOTICE`, the restic, rclone, Go and module licence texts (the modules of both
  binaries, read from the binaries at build time; restic has one MPL-2.0 module, `hashicorp/golang-lru`), the built versions and
  the list of Alpine packages with their licences. CI checks this in the built image (CI - E2E stack).
- `minio-init` and the restore commands in the runbook still run the `pgsty/mc` image as published; we do not copy or push it. An
  offline bundle or registry mirror of the stack's images would be distribution, of `mc` and of Silo (AGPL-3.0).
- Not covered: every image we push also holds Alpine's GPL packages (busybox, apk-tools and others) from the base image, without
  the GPL texts or source; the libraries of our Go binaries and the web bundle ship without licence texts (D-105 follow-up).
- Also fixed: a failed bucket mirror was reported as a successful backup. A run in which a bucket or the config bundle cannot be
  copied still snapshots everything else, is reported as failed, and skips `forget --prune`, so incomplete snapshots do not push
  complete ones out of retention (the repository grows until the cause is fixed).

### D-108 - Client logins (TAQ-25, design PR 5)
- **Date:** 2026-12-08 · **Status:** Accepted. No migration.
- `/users` takes `client_org`. In `VENDOR_REALM` a `client-readonly`-only account must have one, no other account may, its
  `sites` are that client's or `by-client` (stored when none are chosen), and only an unrestricted vendor admin changes it.
  Disabling an account is never refused. A bound account without `sites` is not widened silently.
- Employee ID numbers (choice B) are left out for every caller without `admin`, `supervisor` or `hr`: `/attendance/daily`,
  both attendance reports in JSON, CSV and XLSX, and the recap e-mail and WhatsApp text of a site that has a client.
- OTP (choice I): `client-readonly` joins `mfa-required`, so every existing client user in every realm enrols at the deploy.
- Rollback step 0 is `infra/scripts/client-rollback-check.sh` (read-only, exit 1 while an account must be disabled).
- Operator-facing changes of a release are written in `docs/release-notes.md`.
- Guard data going to a client still needs the owner's UU PDP check; the software does not decide it.
- Not built: web screens for clients and client users (design PR 6), enable guide and rehearsal (PR 7).

### D-109 - No employee ID numbers in any monthly recap (TAQ-25)
- **Date:** 2026-12-08 · **Status:** Accepted (owner). Supersedes the recap rule of D-108. No migration.
- The `monthly_recap` e-mail and WhatsApp text have no employee ID numbers for any site, with or without a client company.
  Recipients are plain addresses, so the server cannot tell a client from staff, and a client of an ungrouped site
  (for example `VENDOR_REALM` empty) would have received them.
- Unchanged: staff see IDs in the web and in CSV / XLSX exports; client users do not.

### D-110 - A deactivation never cuts off the SOS of a running shift (TAQ-66)
- **Date:** 2026-12-09 · **Status:** Proposed (PR #127). The owner has not confirmed the 24 hour bound or the limits
  below. Migration 021. Supersedes "deactivating refuses everything" of the TAQ-30 design.
- A guard has one status for all sites, set by the home site's admin, who may not see a shift at another site or realm.
- `POST /sos` and `/attendance/clock-out` accept a deactivated guard on a shift at the tablet's site, now or at the time
  the request was queued. Sign-in, clock-in, selfie and every other record stay refused, as does everything off shift.
- On a shift: inside the clock window, without an earlier clock-out, of a shift that starts **no later than 24 hours
  after the deactivation**; or clocked in within the last 24 hours. The bound covers back-to-back, split and same-day
  shifts elsewhere, and keeps a dismissed guard from returning indefinitely. `guards.deactivated_at` (set by a trigger)
  holds that moment; guards already inactive at the upgrade get their last change time.
- Templates generate nothing for an inactive guard. Editing or deleting their template keeps the shifts inside the bound
  (detached from the template) and removes the later ones.
- The roster keeps such a guard without a PIN hash, so existing tablet apps show their SOS button on the lock screen.
- Limits, kept rather than letting a deactivated guard write more or listing them off shift:
  - Shifts starting more than 24 hours after the deactivation do not count.
  - The roster lists the guard only while a shift counts: a tablet offline since before the window opened may have no
    button. A long-offline tablet still signs them in, but its SOS is judged by these rules when it arrives.
  - The tablet app offers clock-out only when signed in, and signs a deactivated guard out at the next online status
    check, so an admin usually has to close the open record, once the guard has left the post.
  - A clock-in still queued at the deactivation is refused; the SOS then passes only until shift end plus clock window.
  - An SOS uploaded more than 7 days late loses its time (client limit), is judged at the upload time and is then
    refused unless a shift counts at that moment; the tablet keeps it queued.
  - A device with its tablet credential can backdate `fired_at` into an old shift (flagged `late_sync`, unverified).

### D-112 - Owner answers on TAQ-37 part 2 (supersedes D-111)
- **Date:** 2026-12-09 · **Status:** Accepted (owner). Supersedes D-111 (PR #130, closed unmerged; its A=0 / B=No /
  C=Public and silence on D did not match these picks). Only D ships in this PR.
- **A = 2 — web-triggered update via a host-agent architecture.** Not in this PR. The host runs a root systemd timer
  that reads one request file the API writes to a dedicated volume and calls `infra/scripts/deploy.sh`; the agent
  checks the version itself. Prerequisites that stay open: a first `vX.Y.Z` release must be cut, images must be
  pullable, release tags must be signed and verified by digest, and every release needs a tested down-migration run
  by the agent. Rules for the request path if built: the request holds a version and nothing else; the agent accepts
  only a release newer than the running one, on `init`, with verified signatures; one update at a time with a minimum
  interval; the API refuses to offer the button while `PLATFORM_ADMIN_REALMS` is empty and requires a fresh
  `platform-admin` sign-in with OTP; every request and result goes to the audit log and ops alerts; off by default,
  enabled on the host. Design and build routed to Architect through the CEO before Builder picks it up.
- **B = No — no restore button in the web UI, ever.** A restore destroys data and needs a person to pick which dump
  and what is lost; it stays on the server with the drills of runbook §5.
- **C = Private — release images are private.** Installed hosts need a long-lived registry token in config. The
  storage shape (how the token lands on the host, how it is rotated, how the agent reads it without the API
  container holding it) is still owner input and is routed to Architect through the CEO.
- **D = Yes — `/health` reports the real `APP_VERSION` now.** Shipped in this PR: `backend/internal/handler/health.go`
  no longer carries the `1.0.0` constant; the version is plumbed from `cfg.AppVersion` (`APP_VERSION` env), the same
  source `GET /system/status` already uses (D-099). `/ready` keeps the same value for symmetry. `dev` builds therefore
  report `dev` instead of a stale number.
- TAQ-37 stays **In progress**: A=2 and C=Private are the open parts.

### D-113 - Client companies: web screens and the login-page realm leak fix (TAQ-25, design PR 6)
- **Date:** 2026-12-09 · **Status:** Proposed. Supersedes the "not built" note at the end of D-108. No migration.
- The admin dashboard gets a Settings → Client companies tab for the day-to-day moves vendor admins did only through
  the API until now (list, create, rename, activate / deactivate; D-097). A new-location modal shows a visible
  `client_org` picker for unrestricted vendor admins (`/clients` 403 / 409 hides it for everyone else). The Users page
  binds a `client-readonly` user to one client company (I4), and the site-scope picker gains a third
  "All locations of this client" option (`sites=['by-client']`, D-108 I5).
- **Realm-list leak (TBD #1, owner picked option a).** `/config.js` publishes every realm in `KEYCLOAK_REALMS` as
  options on the login picker; with TAQ-25 that list would enumerate every dedicated-realm customer. The operator trims
  `KEYCLOAK_REALMS` to the vendor realm only; dedicated-realm customers reach their own login by deep link
  `https://<host>/?realm=<realm-id>`. `resolveRealm` reads `?realm=` first, accepts any URL-safe slug (Keycloak enforces
  authentication for that realm, so unlisted realms stay safe to accept) and skips the picker; `LoadingScreen` shows
  "Signing in to: <realm label>" while Keycloak initialises, so a user who followed a deep link sees which organisation
  will authenticate them. No distribution UI for the deep link is built (vendors send it per client, like a VPN link).
- **Tablet picker (TBD #2, Architect default).** Site options whose `keycloak_realm` differs from the tablet's are
  rendered disabled with the inline reason "another organisation", instead of the 409 `device_realm_mismatch` surprise
  (I3, D-104).
- **Trust boundary.** The UI never reveals which realms exist beyond `config.realms`. An invalid `?realm=` id lets
  Keycloak return its own error; `FullScreenMessage` recovery buttons use translated labels, never the realm id.
- **Alternatives considered.** (a) Ship as one big page with a settings sub-shell — rejected: the existing tabbed
  Settings shell keeps review small. (b) Keep the picker and accept the disclosure — rejected: a login page scrape would
  leak the customer list, which the owner refused. (c) Auto-group existing sites by the free-text `client_id` label —
  already rejected by D-097; the label stays a display hint.
- **Consequences.**
  - Operator-facing: before TAQ-25 enable, trim `KEYCLOAK_REALMS` to the vendor realm and hand each dedicated-realm
    customer their `?realm=<id>` link. The entrypoint comment of `web/docker-entrypoint.d/40-securepatrol-config.sh`
    spells this out.
  - Demo mock gains `/clients` CRUD + preview so the Clients tab works in `npm run dev:demo`.
  - PR 7 (enable guide + rehearsal) remains open; this PR does not touch it.
- **References.** `web/src/pages/settings/ClientsTab.tsx`; `web/src/pages/Settings.tsx`;
  `web/src/pages/settings/SiteModal.tsx`; `web/src/pages/users/UserCreateModal.tsx`,
  `web/src/pages/users/UserDrawer.tsx`, `web/src/pages/users/UserFields.tsx`;
  `web/src/pages/settings/DevicesTab.tsx`; `web/src/keycloak.ts`;
  `web/src/bootstrap/{Bootstrap,RealmPicker}.tsx`; `web/src/types/{index,people}.ts`;
  `web/src/demo/{mockApi,world}.ts`; `web/public/config.js` +
  `web/docker-entrypoint.d/40-securepatrol-config.sh`; `web/src/i18n/{en,id,admin.en,admin.id,users.en,users.id}.ts`.

### D-114 - Host-agent architecture for web-triggered updates (TAQ-37 Part 2)

- **Date:** 2026-12-09 · **Status:** Proposed. No migration.
- **Context.** Owner lock on TAQ-37 item 15 picked option 2 of `docs/design-taq-37-update-restore.md:76` (web-triggered via host-agent) against the design-recommended option 0. The admin-only *Settings -> System status* page (D-099) gains a **Prepare update** -> **Apply update** flow.
- **Decision.** A new `garda-host-agent` runs as a dedicated non-root system user on the Ubuntu host under systemd, member of the `docker` group only, with `NoNewPrivileges=yes`, `ProtectSystem=strict`, empty `CapabilityBoundingSet`, an empty shell, and a hardcoded workdir of `/opt/securepatrol`. The API container and the agent speak REST over a Unix domain socket at `/run/garda-host-agent.sock` (0660), with SSE for progress. Illegal states are made unrepresentable by a single `in-progress/` file on `/srv/garda-agent/`. A second concurrent update request is refused 409. Platform-admin + a fresh OTP sign-in is required at the API before any plan or apply. State machine: `Idle -> Planned -> Pulling -> Verifying -> Backing_Up -> Applying -> Applied | Rolling_Back -> {Rolled_Back | Needs_Human}`. Audit logs: journald + an append-only `/var/lib/garda-host-agent/journal.jsonl`, plus the API-side audit log for the human action.
- **Note.** socket inode owned by systemd via socket activation; agent runs non-root and receives the fd via LISTEN_FDS.
- **Alternatives considered.** (a) **sidecar container with `docker.sock`**: rejected -- an API bug becomes host takeover (same reason as the "option 3" row of `docs/design-taq-37-update-restore.md:38`). (b) **exec-in-container via SSH or a privileged helper**: rejected -- needs a listener on the host at least as privileged as option 2 with none of its auditability.
- **Consequences.**
  - *Easier*: single operator can trigger an update from the browser without SSH; audit trail per-update; failure rollback is codified not verbal.
  - *Harder*: one more component to version and sign; the installer gains an agent-install step; the agent itself is a new privileged target and must be reviewed as such.
- **References.** `install.sh` (install path), `infra/scripts/deploy.sh:1`, `backend/internal/handler/system.go:13` (status page), `docs/design-taq-37-update-restore.md:37-39, 54-58`.
- **Related.** D-099 (status page is the entry point), D-032 (`PLATFORM_ADMIN_REALMS`), D-112 (`/health` reports the real `APP_VERSION`, PR #133), D-113 (prior tail), D-115 (cosign keyless verify this agent's `Verifying` state consumes), D-116 (migration pair gate this agent's `Rolling_Back` state consumes).

### D-115 - Release images: cosign keyless signatures + fail-closed verify by the host-agent (TAQ-37 Part 2)

- **Date:** 2026-12-09 · **Status:** Proposed. No migration.
- **Context.** TAQ-70 subsumed: installed hosts will pull images without the CD workflow's short-lived token in-session. Verification at pull time must be strong enough that a compromised registry alone does not deliver a backdoor.
- **Decision.** `cd-deploy.yml` adds a cosign sign-and-attest step for each of the three images (api, web, backup-offsite), using **keyless** GitHub Actions OIDC against Fulcio and Rekor. The host-agent runs `cosign verify` for each image against a compiled-in certificate-identity regex (`^https://github.com/mikbalt/garda-secure/\.github/workflows/cd-deploy\.yml@refs/tags/v.*$`) and OIDC issuer (`https://token.actions.githubusercontent.com`) before `docker compose up`. If any image fails to verify, the update transitions to `Failed_Verify` and never runs `up`. The existing `provenance: mode=max` and `sbom: true` attestations (`cd-deploy.yml` build steps) stay and are checked to exist.
- **Alternatives considered.** (a) **GPG-signed git tags**: rejected -- signs the commit, not the image; doesn't survive a compromised registry. (b) **Keyed cosign** (long-lived hardware-held key): kept as a documented fallback (design note SS9 TBD-1), but default is keyless because it eliminates key-custody as a failure mode and matches the owner's cadence (one developer, infrequent releases).
- **Consequences.**
  - *Easier*: a compromised registry alone cannot push a new release; forensics are automatic via Rekor.
  - *Harder*: Fulcio and Rekor must be reachable from each customer host at update time (Rekor is CDNed, but a strict-egress site needs an allow-list added to its firewall runbook).
- **References.** `.github/workflows/cd-deploy.yml` (cosign sign steps on tag push), `backend/cmd/garda-host-agent/verify.go` (keyless verify), `infra/scripts/deploy.sh:53-62` (digest verify today).
- **Related.** D-096 (installer trust), D-099 (status page), D-114 (agent executes the verify).

### D-116 - Every migration ships a reversible down; CI enforces up -> down -> up (TAQ-37 Part 2)
- **Date:** 2026-12-09 - **Status:** Proposed (this PR). No migration.
- **Context.** Rollback across a migration already requires a `.down.sql` per D-097; the host-agent's `Rolling_Back` state
  (TAQ-37 Part 2, companion decisions) must execute them without human intervention when the irreversible horizon permits.
  The convention is honoured in-tree for migrations 001-021 but was not machine-checked.
- **Decision.** Every migration `<n>_<name>.up.sql` must have a sibling `<n>_<name>.down.sql`. The down's first lines declare
  a header `-- rollback: <lossy|clean>` and, when lossy, `-- loses: <columns/tables/triggers>`; an optional `-- notes:` line
  carries the runbook step the rollback needs. A new `migrations` job in `.github/workflows/ci-backend.yml` grep-checks the
  header on every down, then runs `go test -tags integration -run TestMigrationPair ./internal/integration/` against embedded
  Postgres 16: up every migration, down every migration in reverse, up again, and asserts the public-schema fingerprint
  (columns, constraints, indexes, functions, triggers, views, sequences) is byte-equal between the two ups.
- **Alternatives considered.**
  (a) **Review-only convention**: rejected - a single missing or broken down after the host-agent ships means a 3am rollback
  is a manual script again, defeating the automated `Rolling_Back` state.
  (b) **Shell to `pg_dump --schema-only`**: the design-note wording. Rejected for portability: the embedded Postgres runtime
  is extracted to a temp dir per test run, no stable `pg_dump` on PATH. Deterministic `pg_catalog`/`information_schema`
  queries give the same byte-equality guarantee without a binary on PATH.
- **Consequences.**
  - *Easier*: an automated rollback can trust each `.down.sql`; a missing header or sibling is a build error at PR time.
  - *Harder*: lossy-down migrations must label themselves; PR authors think about the rollback invariants at write time.
  - *Escape hatch*: a truly irreversible migration ships a sibling `<n>_<name>.no-down` (empty) and a DECISIONS entry
    explaining why. Expected frequency: never. The CI gate reads `.no-down` and skips. **Not implemented in this PR**:
    nothing in-tree needs it, and adding the branch without a real caller is dead code; wire it when the first truly
    irreversible migration appears.
- **References.** `backend/migrations/001_init_schema.down.sql` through `021_guard_deactivated_at.down.sql` (headers added),
  `backend/internal/integration/migrations_pair_test.go` (the pair test), `.github/workflows/ci-backend.yml` (`migrations` job).
- **Related.** D-097 (introduced the "run the down script" rollback rule), D-071 (why "restore pre-deploy dump" is unsafe), D-112 (owner choice that this gate pays for), D-114 (host-agent `Rolling_Back` is the consumer), D-115 (cosign keyless verify), D-117 (private GHCR token loader).

### D-117 - Private GHCR, per-customer long-lived registry token in `.env` (TAQ-37 Part 2, resolves TAQ-70 "Released images")

- **Date:** 2026-12-09 - **Status:** Proposed (this PR). No migration.
- **Context.** Owner lock C = Private (TAQ-37 item 15, recorded in D-112): release images stay private on GHCR and each
  installed host logs in to pull them. This supersedes the "yes (the repository already is public)" recommendation of
  `docs/design-taq-37-update-restore.md:81` and subsumes the "Released images" scope of **TAQ-70**. The companion decisions
  are D-114 (host-agent runs the pull) and the cosign verify (reserved at D-115, landing in the parallel PR 2); this entry
  only covers how a GHCR read-only credential reaches the host.
- **Decision.**
  - **Token shape.** Each customer receives a dedicated fine-grained GitHub PAT scoped **only** to `read:packages` on
    `ghcr.io/<owner>/securepatrol/*`, bound to the `garda-releases-bot` service account. No repo scope, no issues, no actions.
  - **Storage.** `/opt/securepatrol/infra/.env` as `GHCR_TOKEN=…`, mode 0600 (existing convention of `install.sh` set_env +
    gen-env.sh chmod + preflight assertion). No new secret volume; `infra/scripts/deploy.sh:44-48`'s `docker login --password-stdin`
    flow already reads `GHCR_TOKEN` from this env. `GHCR_USER` defaults to `github-actions` (compatible with the GitHub-Actions
    token the CD workflow uses on `deploy.sh`'s login).
  - **Bootstrap.** `install.sh --ghcr-token <token>` writes the value to .env on a first install. An interactive run with no
    flag prompts on /dev/tty; a non-interactive run with no flag **fails closed** with an actionable message (do not silently
    continue). A re-run with `--ghcr-token` is warned and ignored — rotations go through the web UI, not the installer.
  - **Agent loader (`backend/cmd/garda-host-agent/token.go`).** The agent abstracts the token source behind `TokenSource` so a
    future GitHub-App on-demand swap is vendor-side only. The `EnvFileSource` re-reads .env on every call, so a rotation
    propagates WITHOUT an agent restart; this is the `StateTokenRotate` transition of the design-§2.1.5 state machine. The
    loader fails closed on three vectors: missing/empty `GHCR_TOKEN`, docker-binary absent, and a registry that rejects the
    credentials (surface: `ErrTokenMissing` / wrapped exec error). Login always runs with `--password-stdin` so the token
    never crosses the process-list.
  - **Rotation.** Yearly (PAT lifetime cap), driven by a monthly vendor cron that emails the owner 30 days before expiry. The
    platform-admin + fresh-OTP gate on `POST /api/v1/system/update/token` lives on the API side and ships in PR 4; this PR
    only wires the agent-side loader and state entry.
  - **Per-customer, not fleet-shared.** One leaked host re-provisions one customer; a fleet-wide shared token would ruin every
    future pull across every customer and prospect on a single leak.
- **Alternatives considered.**
  (a) **GitHub App on-demand installation token**: superior at scale but requires app-credential custody and a per-pull
  outbound to `api.github.com`; revisit at fleet > ~50 customers. The agent interface (`TokenSource`) is shaped so the swap
  is a vendor-side change only.
  (b) **Shared fleet token**: rejected on blast-radius grounds — one leak compromises every future pull across the fleet.
  (c) **Docker secret volume instead of `.env`**: rejected — `.env` is already the universal secret surface this stack
  operates on (D-034, ci-installer asserts mode 0600); a second channel doubles the custody story for no new boundary.
  (d) **Install proceeds with an empty token** (design-note §2.3.6): rejected for the installer. A customer who skips the
  flag today will fail at the first `docker pull` later with a non-actionable "denied" message; failing closed at install
  time is the actionable path.
- **Consequences.**
  - *Easier*: leak of one customer's host does not touch any other customer's ability to pull; the agent's rotation path
    takes effect without an agent restart.
  - *Harder*: N rotations/year once fleet > 1; a provisioning step is added to the purchase runbook; a rotation UI flow
    needs building (PR 4); the installer now has one more required flag on a bare server.
- **References.** `install.sh` (`--ghcr-token`, `ensure_ghcr_token`, `create_env` set_env GHCR_TOKEN), `infra/.env.example`
  (`GHCR_USER`, `GHCR_TOKEN`), `infra/scripts/deploy.sh:44-48` (existing login flow), `backend/cmd/garda-host-agent/token.go`
  (`TokenSource`, `EnvFileSource`, `RegistryClient`), `backend/cmd/garda-host-agent/main.go` (`StateTokenRotate`,
  `(*agent).rotateToken`), `backend/cmd/garda-host-agent/token_test.go`, `infra/scripts/test-install.sh` (fail-closed +
  warn-ignored cases), `.github/workflows/ci-installer.yml` (passes `--ghcr-token`).
- **Related.** D-096 (installer trust), D-112 (owner choices), D-114 (host-agent architecture, consumer of this loader),
  D-115 (cosign keyless verify, parallel PR 2), D-116 (migration pair gate).

### D-118 - /system/update API with platform-admin + fresh-OTP gate, file-drop wire to host-agent, ops_update_stuck alert kind (TAQ-37 Part 2)

- **Date:** 2026-12-09 - **Status:** Proposed (this PR). No migration.
- **Context.** D-114 picked a host-agent architecture for web-triggered updates and reserved the API side for a later PR;
  this is that PR. The agent skeleton (D-114 / PR #135), cosign verify (D-115 / PR #138) and GHCR token loader
  (D-117 / PR #139) are already merged. The browser-facing routes were deliberately left out of those PRs so the
  platform-admin+OTP gate, request-file wire, SSE tail and audit-log shape could land as one reviewable unit.
- **Decision.**
  - **Routes.** Three handlers on `backend/internal/handler/system.go` (extending the D-099 file, not
    `health.go` which skipjack owns):
    - `POST /api/v1/system/update/plan {target:"vX.Y.Z"}` -> 201 `{request_id}`
    - `POST /api/v1/system/update/apply {request_id}` -> 202 `{request_id}`
    - `GET  /api/v1/system/update/stream?id=<request_id>` -> SSE
  - **Auth gate.** A new `middleware.RequirePlatformAdminFreshOTP(realms, window)` combines three checks and
    short-circuits at the first failure: platform-admin role, realm in `PLATFORM_ADMIN_REALMS`, and `auth_time`
    within `window` (default 10 min via `UPDATE_FRESH_OTP_WINDOW`). It returns 403 when `PLATFORM_ADMIN_REALMS`
    is empty (matches D-099's bar for platform ops; an install that never configured it stays closed). The
    `Principal` struct gains an `AuthTime` field populated from the JWT `auth_time` claim Keycloak emits on
    primary sign-in.
  - **Wire shape (design §2.1.3 single-field wire, kept).** Each verb drops a single JSON file via write-to-`.tmp`
    + rename into `UPDATE_REQUESTS_DIR` (default `/srv/garda-agent/requests`, bind-mounted into the API container
    read-write and into the agent read-only through its own bind). Basename is `<uuid>.<action>.json` so the
    agent's inotify watcher can route without opening the file first. Payload is exactly
    `{request_id, action, target?, actor:"realm/username", requested_at}`; the agent ignores every other field by
    design, so a compromised API that smuggles a `path` or `cmd` cannot escape. `target` is re-validated on the
    API side against the exact same regex `cd-deploy.yml` and the agent's `verify.go` use
    (`^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$`) before any write.
  - **SSE.** `GET /system/update/stream?id=<uuid>` tails `UPDATE_RESULTS_DIR/<uuid>.jsonl` (Fiber's
    `SetBodyStreamWriter` over the standard bufio.Reader loop, 200ms poll when at EOF, 30min watchdog, caller
    context cancels early). Each JSON line becomes a `data:` SSE event. The stream closes on any line whose
    `state` is a terminal state from design §2.1.5 (`applied`, `rolled_back`, `failed_pull`, `failed_verify`,
    `failed_backup`, `needs_human`), on the client disconnecting, or on timeout. nginx: `X-Accel-Buffering: no`.
  - **Audit.** The existing `middleware.Audit` already covers every POST/PUT/PATCH/DELETE under `/api/v1`, so
    plan + apply write to `audit_log` with no new helper. Actor is the platform-admin realm/username. The agent's
    own journald + `/var/lib/garda-host-agent/journal.jsonl` are the second half of the audit chain per D-114
    §2.1.6; keeping the API audit synchronous matches every other admin write in the repo.
  - **Concurrency.** The API does not track in-flight updates: the agent's single `in-progress/` file is the
    serialisation point (design §2.1.5, `pstack:principle-separate-before-serializing-shared-state`). Two
    concurrent POSTs that reach the API both succeed at writing their request file; the agent's state machine
    refuses the second one with a `409 update_in_progress` line to its `results/<id>.jsonl`, which the SSE
    forwards.
  - **Hot-spot discipline (CLAUDE.md:20-22).** `backend/cmd/securepatrol/main.go` is untouched — the handler
    reads `UPDATE_REQUESTS_DIR` / `UPDATE_RESULTS_DIR` / `UPDATE_FRESH_OTP_WINDOW` off `h.Cfg`, so no new wiring
    is needed in the hot-spot `main.go`.
  - **Resolves Architect TBD #3 (Needs_Human alert kind).** New constant
    `notification.EventOpsUpdateStuck = "ops_update_stuck"` appended to `OpsEventTypes`; `GET
    /notifications/ops-event-types` therefore lists it alongside `ops_backup_failed`, so operators can route
    `Needs_Human` through the existing ops alert channels. The agent is the publisher (PR 7+); this PR only
    reserves the kind and makes the UI able to subscribe to it.
- **Alternatives considered.**
  (a) **Unix socket instead of file-drop.** The agent exposes `/update/plan`, `/update/apply`, `/update/stream`
      on its unix socket (PR 1 skeleton). Both channels work; the design doc settled on file-drop for plan/apply
      (§2.1.3) and the task preamble says "If PR 1/2/3 settled file-drop, keep file-drop. Do not invent a second
      channel." PR 1-3 ship the socket as skeleton only; the file-drop request layout is the one carried over
      verbatim.
  (b) **Track in-flight updates on the API side with Redis.** Rejected — the agent's `in-progress/` file is
      already the invariant and adding a Redis flag introduces a second source of truth that can disagree with
      the agent on recovery (D-114 §2.1.5).
  (c) **`platform_admin_required` gate reused as-is.** Rejected — the existing `RequirePlatformAdmin` admits any
      platform-admin when `PLATFORM_ADMIN_REALMS` is empty. For update-triggering we fail closed on empty realms
      (design §2.1.3: "Refuses with 403 while PLATFORM_ADMIN_REALMS is empty"); the new `FreshOTP` guard
      enforces both the empty check and the `auth_time` window. The existing gate stays on `/system/status` and
      the other install-wide reads.
- **Consequences.**
  - *Easier*: the browser flow in PR 5 has a stable API contract; audit log and ops alerting both route through
    the same channels every other admin write already uses; a web client with stale JWTs cannot start an update
    even if it still has a valid bearer.
  - *Harder*: the API container now needs read-write access to `/srv/garda-agent/requests` and read-only access
    to `/srv/garda-agent/results` (compose bind added in PR 7); Keycloak must emit `auth_time` in access tokens
    (Keycloak default), else the gate always 403s.
- **References.** `backend/internal/handler/system.go` (plan/apply/stream handlers + tail loop),
  `backend/internal/handler/handler.go` (route mount), `backend/internal/middleware/auth.go`
  (`Principal.AuthTime`, `RequirePlatformAdminFreshOTP`), `backend/internal/config/config.go`
  (`UpdateRequestsDir`, `UpdateResultsDir`, `UpdateFreshOTPWindow`),
  `backend/internal/notification/notifier.go` (`EventOpsUpdateStuck`),
  `backend/internal/integration/system_update_test.go` (plan + apply + 403 empty-realms + 403 stale OTP +
  SSE ordering and terminal-state close).
- **Related.** D-032 (`PLATFORM_ADMIN_REALMS`), D-099 (status page is the entry point), D-114 (host-agent
  architecture this PR plugs the API side into), D-115 (cosign verify runs after apply), D-116 (migration pair
  gate the `Rolling_Back` state consumes), D-117 (GHCR token loader; rotation UI flow is a follow-up PR).

### D-119 - Web UI: Prepare update / Apply update with SSE subscriber (TAQ-37 Part 2)

- **Date:** 2026-12-09 - **Status:** Proposed (this PR). No migration.
- **Context.** D-118 landed the three `/system/update/*` routes on the API. This PR is the browser side of that
  contract: the operator sees the available release on *Settings → System status* and drives the host-agent
  (D-114) to install it, without logging in to the server. The agent still owns the state machine; the UI only
  subscribes.
- **Decision.**
  - **Capability.** A new `startUpdate` capability (`platform-admin` only) and a `canStartUpdate(roles,
    authTimeMs, now?)` helper in `web/src/lib/roles.ts`. The button is **hidden** (not disabled) when either
    the role is missing or Keycloak's `auth_time` is older than `FRESH_OTP_WINDOW_MS` (10 min, matches
    `UPDATE_FRESH_OTP_WINDOW` on the backend). `useAuth().canStartUpdate()` wires `auth_time` into the hook; a
    stale sign-in cannot even open the panel, so the operator sees "sign in again" before a 403, not after.
  - **Panel component.** New `web/src/pages/settings/SystemUpdateTab.tsx` exports `SystemUpdatePanel({target,
    onClose})`. On mount it `POST /system/update/plan {target}` and opens the SSE. On the `planned` event the
    *Apply update* button surfaces; on click the panel `POST /system/update/apply {request_id}`. Each SSE line
    is rendered as a timeline row with a state label and optional message.
  - **SSE subscriber.** `web/src/api/updateStream.ts` opens `GET /system/update/stream?id=…` via `fetch` with
    the Keycloak bearer (axios does not stream in the browser), splits on blank-line SSE frames, parses each
    `data:` payload, and dispatches `onEvent`. It closes on terminal state, server EOF, 403, or caller
    `close()`. `useEffect` cleanup calls `close()`, so unmount terminates the stream cleanly (a leftover
    ReadableStream would otherwise keep a connection open until the browser decides).
  - **403 render path.** A 403 on plan/apply or on the stream renders a translated banner (`forbidden` or
    `stale`) with a Close button and no retry. The operator either configures `PLATFORM_ADMIN_REALMS` on the
    server (D-118) or re-authenticates with OTP; the UI does not loop.
  - **i18n.** `sys.up.*` keys in `system.en.ts` and `system.id.ts`, parity-locked by the existing
    `parity.test.ts`. Progress labels mirror the agent's state machine (D-114 §2.1.5) so a reviewer can map UI
    lines to the TLA-ish diagram directly.
  - **Demo mode.** The axios mock adapter answers plan + apply, and `registerDemoScript` feeds the SSE helper a
    scripted timeline `pulling → verifying → backing_up → applying → applied` on ~500 ms cadence. `npm run e2e`
    exercises the happy path under the production CSP without a backend.
  - **No new deps.** React 19 + Tailwind + axios + `fetch` only; no `eventsource` polyfill (browsers have it
    natively, but we need `Authorization` headers which `EventSource` cannot send, so fetch+ReadableStream is
    the simpler single path).
- **Alternatives considered.**
  (a) **Separate `/system/update` route in `web/src/App.tsx`.** Rejected — the panel is a leaf of
      *Settings → System status* (D-099) and never stands on its own; a top-level route doubles the
      navigation story for zero gain.
  (b) **`EventSource` for SSE.** Rejected — cannot attach `Authorization: Bearer <jwt>`; adding
      `?access_token=` to the URL would leak the token into nginx + journald logs on the production stack.
  (c) **Client-polled progress against `GET /system/update/stream` wrapped in axios.** Rejected — axios has
      no streaming response in the browser, so wrapping it would mean polling with offsets the backend does
      not expose. SSE is the contract D-118 shipped.
  (d) **Client-side check against `PLATFORM_ADMIN_REALMS`.** Rejected — the web has no reliable signal for
      whether the realm is listed server-side; the backend 403 is the source of truth and the fresh-OTP
      client gate prevents the common "operator forgot to re-OTP" case before it 403s.
- **Consequences.**
  - *Easier*: operators drive a release end-to-end from one tab; no SSH required for the happy path; the
    demo build provides the feature to prospects without a backend; unit + e2e tests prove the plan→apply
    sequence and the 403 render path without needing the host-agent.
  - *Harder*: the web and backend are now coupled through the `SystemUpdateEvent` shape (states mirror the
    agent). Any new agent state must land in `web/src/types/index.ts` + both i18n dictionaries in lockstep.
    This is enforced by the parity test, not by a type reference against the Go source.
- **References.** `web/src/lib/roles.ts` (`startUpdate`, `canStartUpdate`, `FRESH_OTP_WINDOW_MS`),
  `web/src/keycloak.ts` (`getAuthTime`), `web/src/hooks/useAuth.ts` (`canStartUpdate()`),
  `web/src/api/updateStream.ts` (SSE subscriber + demo synthesiser),
  `web/src/pages/settings/SystemStatusTab.tsx` (CTA),
  `web/src/pages/settings/SystemUpdateTab.tsx` (panel),
  `web/src/types/index.ts` (`SystemUpdateEvent`, `SystemUpdatePlan`, `SystemUpdateApply`),
  `web/src/i18n/system.en.ts` + `system.id.ts`,
  `web/src/demo/mockApi.ts` (plan + apply handlers),
  `web/e2e/features.spec.ts` (happy-path e2e),
  `web/src/pages/settings/SystemUpdateTab.test.tsx` (plan + apply + 403 render path + stream close).
- **Related.** D-032 (`PLATFORM_ADMIN_REALMS`), D-099 (entry point), D-114 (host-agent state machine
  mirrored by the UI), D-115 (cosign verify is a `verifying` line), D-117 (GHCR token loader; rotation UI
  flow is a follow-up PR), D-118 (API routes this PR consumes).

### D-120 - Host-agent IPC uses pinned GID 10100 (`garda-api`) shared between the API container's `app` user and the `garda-host-agent` system user; `/srv/garda-agent/{requests,results}` are mode 2770 SGID (TAQ-37 Part 2)

- **Date:** 2026-12-10 - **Status:** Proposed (this PR). No migration.
- **Context.** PRs 1-6 of TAQ-37 Part 2 shipped the host-agent (D-114), the cosign keyless verify (D-115),
  the GHCR token flow (D-117), the `/system/update/{plan,apply,stream}` API (D-118) and the web UI (D-119).
  The API container writes single-field request files under `UPDATE_REQUESTS_DIR=/srv/garda-agent/requests`
  and tails the agent's per-run JSONL under `UPDATE_RESULTS_DIR=/srv/garda-agent/results` for SSE. Those
  paths were not bind-mounted into the container yet, and `backend/Dockerfile:29` created the `app` user
  with Alpine `-S` (dynamic UID/GID) while `install.sh:383-385` (PR 1) chowned the agent dirs to
  `garda-host-agent:garda-host-agent` mode 0750 — unreachable from the container. §2.1.4 of the design note
  said the agent is "member of `docker` group only"; §2.1.6 referenced an `api-group` that was defined
  nowhere. Owner-routed question to Architect 2026-12-10 picked a pinned shared GID.
- **Decision.**
  - **Pinned UID/GID.** `backend/Dockerfile` creates `app:app` with fixed UID/GID 10100
    (`addgroup -g 10100 -S app && adduser -S -G app -u 10100 …`). 10100 sits above the typical Alpine
    system range (100-999) and below dynamic users (1000+) so it does not collide with
    `garda-host-agent` (<1000).
  - **Shared host group.** `install.sh:install_host_agent` creates a system group `garda-api` at GID 10100
    (`groupadd -g 10100 -r garda-api`), adds `garda-host-agent` to it, and chowns
    `/srv/garda-agent/{requests,results}` to `garda-host-agent:garda-api` mode **2770** (SGID). SGID forces
    files written by either side to inherit group `garda-api`, so the API's `app` (primary gid 10100) can
    read files the agent wrote and the agent can read files the API wrote regardless of writer's primary
    group. The `in-progress/` directory stays agent-only (0750) — the API never binds it.
  - **systemd unit.** `infra/systemd/garda-host-agent.service` adds `garda-api` to `SupplementaryGroups`
    (`SupplementaryGroups=docker garda-api`); `ReadWritePaths=/opt/securepatrol /srv/garda-agent
    /var/lib/garda-host-agent` already covers the subdirectories.
  - **Compose wire.** `infra/docker-compose.app.yml` bind-mounts the two paths into the API container at
    the same in-container paths the handler already reads from `h.Cfg.UpdateRequestsDir`
    (`/srv/garda-agent/requests`, read-write) and `h.Cfg.UpdateResultsDir` (`/srv/garda-agent/results`,
    read-only — the API only tails, never writes). `create_host_path: true` keeps `make up` on a fresh
    local checkout from failing on the mount itself; permissions remain the installer's responsibility.
- **Alternatives considered.** (A) Chosen (pinned shared GID). (B) Run the API container as
  `garda-host-agent`'s UID via compose `user:` — rejected: collapses the API container's trust zone into
  the host-agent's identity, so a compromised API container inherits the agent's host identity and
  invalidates the "API container never touches Docker" guarantee of §2.1.3 + §6 threat #2. (C)
  World-writable 1777 on the shared dirs via tmpfiles.d — rejected: widens the attack surface from
  "compromised API container can request an update" to "any host process can request an update";
  explicitly forbidden by the task ("no permission relaxation"). Supersedes the §2.1.4 "docker group
  only" wording and renames §2.1.6's `api-group` to `garda-api` for consistency.
- **Consequences.**
  - *Easier*: operators run `install.sh` once and the API container reaches the agent on first boot; no
    docker-socket mount; no host-wide write permission on the shared dirs; one-line Dockerfile pin is the
    only container change.
  - *Harder*: the `app` user's UID is now a baked-in number — containers running alongside this image on
    a Linux host that allocates UID 10100 to another system user will see the collision. GID 10100 must
    not be reused for anything else in a future installer step. The systemd unit's
    `SupplementaryGroups=docker garda-api` only takes effect on units that re-exec after `install.sh`
    updates the group membership; a fresh install does `systemctl enable --now` after chown, so this is
    automatic, but an operator who installs the agent manually must `systemctl restart garda-host-agent`.
- **Smoke-test.** Fresh `make up` on a host that has run `install_host_agent`: `curl -X POST
  /api/v1/system/update/plan -d '{"target":"v0.1.0"}'` returns a `request_id`; `ls -lan
  /srv/garda-agent/requests/` shows a file owned by `10100:10100` mode 0640; the agent's
  `journalctl -u garda-host-agent` shows `inotify` picking it up; `GET
  /api/v1/system/update/stream?id=<request_id>` forwards the agent's JSONL lines to SSE until the
  terminal state. (Run on an Ubuntu VM with Docker; dev machines without the installer skip the mount
  because Docker Desktop host paths do not exist.)
- **References.** `backend/Dockerfile:29` (pinned UID/GID 10100), `install.sh:install_host_agent`
  (group + chown), `infra/systemd/garda-host-agent.service` (`SupplementaryGroups`),
  `infra/docker-compose.app.yml` (api service `volumes`), `backend/internal/handler/system.go:141-173`
  (writer; mode 0640 comment pointing to this entry), `backend/internal/config/config.go:165-166`
  (in-container defaults), Architect note at
  `C:/Users/admin/.orca/bots/architect/memory/garda-host-agent-and-private-images.md` §2.1.3-§2.1.6.
- **Related.** D-114 (host-agent architecture; this PR completes its deployment surface), D-117 (shares
  the same bind directory for the `token-rotate.json` request), D-118 (writer of the request files),
  D-119 (web UI that drives the plan/apply flow).
### D-121 - Tablet: Night Watch · Graphite brand (v1.1) as an example on lock, home, patrol and SOS
- Status: accepted 2026-12-08. Display only: no change to behaviour, API, outbox, i18n keys or touch sizes. Mobile counterpart of the web example (D-106).
- **Tokens.** `BukuColors.graphiteLight` and `graphiteDark` sit next to Buku Jaga with the same fields and the web's `.theme-graphite` values: gray from the logo's Garda Slate, no blue; graphite (light) or white (dark) marks active and live; colour is status only; SOS `#D92D30` with white (4.8:1). `BukuColors` gained `radius`/`cardRadius` (Buku Jaga 6/10, Graphite 0), `sans` and a `graphite` flag; shared widgets read them, so they follow either brand.
- **Scope.** As on the web, screen by screen: `GraphiteScope` (`lib/theme/graphite.dart`) puts the Graphite theme of the current brightness on the lock/PIN screen, home, the patrol flow (route picker, running patrol, summary) and the SOS delivery strip (app-wide). Dialogs and sheets opened there follow it. Every other screen keeps Buku Jaga.
- **Both themes, dark first.** The tablet follows the system mode (D-083) and is used outdoors by day and on night shifts, so both are designed: dark (Graphite 925/900, the brand's "Night Watch") keeps glare low at night; light (paper and white, graphite text) stays readable in sunlight. Every text, status and SOS pair is at least 4.5:1 in both (`theme_test.dart`).
- **Shape and type.** Corners are sharp. The one filled main action of a screen (home "Mulai/Lanjutkan patroli", patrol "Pindai QR" and "Selesaikan", the PIN OK key, the SOS "Tanggapi") has a 10 dp 55 degree cut on its top-right (`CutCornerBorder`). Status dots, avatars, PIN dots, keypad keys and checkpoint markers are squares. Archivo is self-hosted as the same latin variable file as the web (`assets/fonts/Archivo-Variable.ttf`, converted from woff2; OFL in `OFL-Archivo.txt`); Flutter maps `fontWeight` to its weight axis, so only headings set a width variation (112). IBM Plex Mono stays for times, codes and counts.
- **Screens.** Lock: GARDA wordmark (`assets/brand/garda-wordmark.png` from the design repo, tinted with the text colour), selected guard outlined in the active colour. Home: the SOS alert is a red-tinted card with a red edge and a red cut-corner action, like the web's docked card; report actions have neutral icons; uppercase section label. Patrol: the Patrol Line replaces the segmented bar (55 degree parallelogram nodes: on time neutral gray, late amber, overdue orange outline, missed red, next outlined in the active colour); on-time checkpoints are gray, not green. SOS button: a red square whose hold fills a white bar along the bottom edge (still 2 s, at least 64 dp). The SOS strip now has its own `Material`, so its text no longer falls back to the debug style above the navigator.
- **Screenshots.** `screenshots/catalog_shots_test.dart` renders all 25 screens (tablet and phone, light and dark); the before/after images live outside the repo (only D-122's three screens are kept, in `mobile/docs/before-after/night-desk/`). The report screens' submit button now uses the theme font (it fell back to the system font). `loadAppFonts` (test harness) loads Plex, Archivo and Lucide again (it still looked for the removed Inter files).
- **Not done.** Clock-in, incident, defect, visitors, outbox, SOS alerts, device info and setup screens are still Buku Jaga. The SOS alerts screen opened from the home card is therefore Buku Jaga. Not seen on a device or emulator (widget renders only). When every screen has moved, make Graphite the app theme, drop `GraphiteScope` and update D-083.

### D-122 - Tablet: Night Desk layout on lock/PIN, home and patrol running
- Status: accepted 2026-12-10.

Builds on D-121 (Graphite palette, Archivo, sharp corners). D-121 changed colour, shape and type but kept the old layouts, so the change was hard to see. The three screens a guard uses most now follow the "Night Desk" components of the design system (garda-design `index.html` / `brand.html`).

- **Always dark.** These three screens (and the patrol flow they open) use Graphite dark whatever the device setting: `GraphiteScope(alwaysDark: true)`. The design system is dark-first and most rounds are at night. Trade-off: no light version in bright daylight on these screens; revisit if guards report glare.
- **Kit.** `mobile/lib/theme/night_desk.dart`: Cut Tag (parallelogram label), status badge (square dot + tint), number tile, cut texture (55 degree hairlines on the header band), notch marker, header clock, and a full-size Patrol Line (`PatrolLineBig`) with numbered, named and timed nodes.
- **Lock/PIN.** Textured header with the wordmark and a big mono clock; extended Archivo headline; flat guard tiles with mono employee IDs, the selected one raised with a light edge; six square PIN cells; square mono keypad with the cut-corner OK.
- **Home.** Textured header (guard, verified badge, clock, sync, lock); the live round as a hero with LIVE tag, Patrol Line, next checkpoint and the one cut-corner action; shift / checkpoints / send-queue number tiles; today's ledger with mono times, notch markers and QR/manual tags; report actions as tiles; SOS in a dark rail. Open SOS alerts show as the design system's red banner with a big mono time.
- **Patrol running.** LIVE tag in a dark app bar; progress card with a big mono count and the labelled Patrol Line; next-checkpoint card with a light (red when overdue) edge, a big extended name, a status badge and the cut-corner "Pindai QR"; checkpoint rows with mono numbers, slanted nodes and status badges.
- **Kept.** Behaviour, all i18n (four new keys `nd.*` in both languages), 56 dp touch targets and the 64 dp SOS / scan buttons. Tests updated for the always-dark palette and `PatrolLineBig`.
- **Screenshots.** `mobile/docs/before-after/night-desk/` (tablet and phone, before = current app, after = Night Desk).

### D-124 - Go toolchain bumped to 1.26.12, golang.org/x/net to v0.64.0 (stdlib CVE sweep)
- Status: accepted 2026-12-11.

Security Scan (govulncheck) on `init` fails five stdlib vulnerabilities (GO-2026-7037, 7039, 7049, 7051, 7052) reachable from `internal/push/fcm.go`, `internal/export/export.go`, `internal/middleware/auth.go`, `internal/storage/minio.go`, `cmd/securepatrol/main.go` and `kcadmin/kcfake/fake.go`. All are fixed in Go 1.26.12 + `golang.org/x/net` v0.64.0.

- **Change.** `backend/go.mod` `toolchain go1.26.11 -> go1.26.12`; `golang.org/x/net v0.63.0 -> v0.64.0`; `go mod tidy`. `backend/Dockerfile` and `infra/backup-offsite/Dockerfile` pin `ENV GOTOOLCHAIN=go1.26.12` on the builder stage so the floating `golang:1.26-alpine` tag cannot resolve to an older patch. No source code change: new x/net is wire-compatible for the HTTP/2 and IDNA paths we call.
- **Policy fit.** Same shape as D-091 (Node 24 LTS) and the React 19 / Vite 8 bumps under TAQ-40: toolchain-only, isolated PR, no feature work. Supersedes the Go row in `docs/maintenance.md` (still "1.26") on the next sweep.
- **Verification.** `go build ./...` and `go vet ./...` green locally on Windows with Go 1.26.11 (`GOTOOLCHAIN=local`). CI Security Scan on the PR branch must flip green on the merge commit; that is the acceptance gate.

### D-125 - Public cert path: private CA only, no public/ACME cert in the shipped product ([TAQ-67](https://linear.app/taqyudin/issue/TAQ-67))
- Status: accepted 2026-12-11.

GARDA installs ship a **private CA** (`infra/scripts/certs.sh` → `ca.pem`, 10 years, name-constrained to `SERVER_HOST` + `localhost`). The server certificate is signed by that CA; every tablet and operator PC trusts the one `ca.pem`. We do **not** ship a public/ACME certificate in the default install because most real deployments run on a LAN hostname or IP where public CAs cannot issue, and because the private CA keeps the whole chain under the customer's control (self-hosted; no SSH-in, see D-127).

- **Doc.** [docs/tls-ca.md](docs/tls-ca.md): how to generate `ca.crt` with `infra/scripts/certs.sh`, install it on Windows (`certmgr` → Trusted Root), macOS (Keychain → System → Always Trust) and Linux (`/usr/local/share/ca-certificates/` + `update-ca-certificates`), and verify the chain with `openssl s_client` or `curl --cacert`. README now links to it from the TLS section.
- **ACME path kept.** A customer who runs on a public hostname can still swap in a Let's Encrypt cert; the procedure is in `docs/runbook.md` §6 (`scripts/acme.sh`, D-067). This decision is about the default install, not a prohibition.
- **Related.** D-067 (ACME tooling on Pebble), D-053 (brand rename kept `securepatrol-ca.crt` filename), D-127 (support scope excludes operator-side deployment, including CA install on PCs).

### D-126 - Licence enforcement model: trust-based, LICENSE only ([TAQ-68](https://linear.app/taqyudin/issue/TAQ-68))
- Status: accepted 2026-12-11.

No runtime licence check, no licence key, no hard gate. The product is governed by the proprietary [LICENSE](LICENSE) file and the `UNLICENSED` manifest (D-105). Supersedes the open "licence enforcement" question of TAQ-68 on the trust-based option.

- **Why not a key.** GARDA is self-hosted; a hard gate would need a phone-home or an offline-licence file, both of which raise the deployment surface area the standard support tier (D-127) is explicitly not sized for. Audit and recourse are through the proprietary licence and the customer contract, not the code.
- **Scope.** Applies to the GARDA product only. Third-party components keep their own licences (see `LICENSE` and each image's notice file, D-107).
- **Related.** D-105 (proprietary licence + `UNLICENSED` manifest), D-107 (off-site backup image licence notices), D-127 (support scope).

### D-127 - Support scope: Standard tier, business-hours WIB, product bugs only ([TAQ-69](https://linear.app/taqyudin/issue/TAQ-69))
- Status: accepted 2026-12-11.

One support tier: **Standard.** Response window Monday to Friday, 09:00 – 18:00 **WIB** (UTC+07:00). In scope: bugs in the GARDA product (backend, web, tablet). Out of scope: deployment, day-to-day operations, infrastructure, on-site physical security. The GARDA team **does not SSH into customer servers**; there is no managed tier — self-hosted installs are customer-operated (the customer holds root, backup keys and signer keys).

- **Doc.** [SUPPORT.md](SUPPORT.md) at the repo root: tier, window, in/out of scope and escalation (open a GitHub Issue with version + repro + redacted logs). README links to it from the Support section.
- **Why one tier.** Matches the licence model (D-126, trust-based) and the installer story (TAQ-35, D-096, one-command install the customer runs); a managed tier would need an operations SLA and a customer-access channel that D-125 and the private-CA story deliberately exclude.
- **Related.** D-096 (one-command installer), D-105 / D-126 (licence), D-125 (private CA, customer-held keys).

### D-128 - nginx upstreams are a closed allowlist; CI grep enforces it structurally ([TAQ-10](https://linear.app/taqyudin/issue/TAQ-10))
- Status: accepted 2026-12-11.

nginx (`infra/nginx/nginx.conf`) may only `proxy_pass` to four named upstreams: `api_backend`, `web_frontend`, `keycloak_backend`, `minio_backend`. No catch-all `proxy_pass`, no wildcard upstream, no `proxy_pass` to a unix socket, and no `proxy_pass` / `root` / `alias` that reaches `/srv/garda-agent/*` or `/var/lib/garda-host-agent/*`. The invariant is encoded as a CI gate (`infra/scripts/check-nginx-upstreams.sh`, run by `ci-infra.yml` → *validate-nginx*), not a comment: the grep *is* the check, and it runs against the real `nginx.conf` on every PR plus a synthetic bad fixture that must fail (so a regression is visible at review time).

- **Why.** The host-agent (D-114) is a privileged side-channel reached only through bind-mounted files (D-120, `/srv/garda-agent/{requests,results}`). A later refactor that added a generic `location / { proxy_pass ... }` fallback, a unix-socket proxy, or an `alias` into those paths could expose it by accident; a two-year-later contributor adding a `/debug` block will not read the D-114 memo on the way. Encode the lesson in CI, not in docs (pstack:principle-encode-lessons-in-structure).
- **A legitimate new upstream** (a future Grafana reverse-proxy via nginx, for instance) extends the allowlist in `check-nginx-upstreams.sh` in the same PR. That is a feature, not a bug.
- **Scope.** This is PR 1 of 4 for TAQ-10 (production TLS). PRs 2–4 land the previous-leaf rollback slot, the leaf-rotation systemd timer, and the runbook; each gets its own DECISIONS entry. Architect brief at `~/.orca/bots/architect/memory/garda-secure-tls.md` §5.2 PR 1 (lines 617–632) and §2.1 "Host-agent socket compatibility" (lines 180–184).
- **References.** `infra/scripts/check-nginx-upstreams.sh`, `.github/workflows/ci-infra.yml` (*validate-nginx* job), `infra/nginx/nginx.conf:63-85` (the four upstreams today).
- **Related.** D-114 (host-agent architecture), D-120 (host-agent IPC file layout; shared pinned-GID bind mounts), D-034 (deployment model: one box per site).

### D-129 - Leaf rotation keeps a single-slot `prev/` for one-step rollback ([TAQ-10](https://linear.app/taqyudin/issue/TAQ-10))
- Status: accepted 2026-12-11.

`infra/scripts/certs.sh` copies the current `nginx/certs/cert.pem` + `key.pem` into `nginx/certs/prev/*.prev` (dir mode 700, key mode 600) *before* the atomic `mv` that installs the new leaf. The slot has exactly one entry: each rotation overwrites it. `make certs-restore-previous` (new target; wrapper around `scripts/certs-restore-previous.sh`) verifies the backup against `ca.pem` and that the pair matches, swaps it back into place, and reloads nginx; the slot is consumed, so a second rollback needs another rotation first. `scripts/preflight.sh` warns when `nginx/certs/prev/` is present with the wrong mode. `.github/workflows/ci-infra.yml` → *scripts* runs the full rotate-then-rollback round trip on every PR.

- **Why.** A bad automatic rotation (wrong SAN, corrupt, clock glitch, nginx `-t` refuses to reload) locks operators out at dawn. One slot is enough to buy them the minutes to recover (`make certs-restore-previous`). The real path out of a repeated bad rotation is "rotate again, by hand", not more history slots.
- **Single slot, not a dated ring** (CEO pick on Architect TBD #1 = D). A `.history/<date>/` tree would need a retention policy, a GC, and would keep key material on disk for the lifetime of the box; the audit value of forensic replay does not justify that. One slot keeps the recovery flow and the disk footprint minimal.
- **Fail-closed on the live leaf.** The `cp` to `prev/` runs under `set -e`; if it fails, the script aborts before the atomic `mv` of the new leaf into place. The live leaf is never overwritten with a successor whose predecessor could not be saved.
- **Scope.** PR 2 of 4 for TAQ-10. PR 3 adds the daily systemd timer that drives rotation unattended; PR 4 updates the runbook. Architect brief `~/.orca/bots/architect/memory/garda-secure-tls.md` §2.5.1 (lines 371–388) and §5.2 PR 2 (lines 634–659).
- **References.** `infra/scripts/certs.sh` (prev/ block after `openssl verify`), `infra/scripts/certs-restore-previous.sh` (new), `infra/scripts/preflight.sh` (prev/ layout warning), `infra/Makefile` (`certs-restore-previous` target), `.github/workflows/ci-infra.yml` → *scripts* (round-trip rotate+rollback test).
- **Related.** D-128 (TAQ-10 PR 1, nginx upstream allowlist); the pending PR 3 will reference this entry for its rotation design.

### D-130 - Leaf rotation on-box systemd timer: daily tick + 4 h randomised delay, renews when <30 days remain, delegates to the D-129 prev/-slot rotation ([TAQ-10](https://linear.app/taqyudin/issue/TAQ-10))
- Status: accepted 2026-12-11.

A new systemd pair `infra/systemd/garda-certs-renew.{service,timer}` drives leaf rotation on-box: the timer fires `OnCalendar=daily` with `RandomizedDelaySec=4h` (`Persistent=true` catches a missed tick when the box was off), and the oneshot service runs `infra/scripts/certs-renew-if-due.sh`. The wrapper is thin on purpose: `openssl x509 -checkend $((30*86400))` against the live `nginx/certs/cert.pem`, then one of two paths — if ≥30 days remain, exit 0 silently (idempotent no-op); else `make certs-renew` (D-129 hardened `certs.sh`: `cp → prev/`, atomic `mv`, mode fixups) followed by `docker compose exec -T nginx nginx -s reload`. `set -eu` plus sequential ordering keeps the reload gated on a successful rotation: a failed rotation aborts before the reload, so nginx keeps serving the previous leaf (fail-closed). `install.sh` grows an `install_certs_renew` step, mirroring `install_host_agent` (same `command -v useradd` stub gate for the test harness); it is called from the main flow after the host-agent step. `infra/scripts/test-certs-renew-if-due.sh` (new) covers both branches against real openssl `-checkend` on a 20-day and a 60-day fake leaf, plus a missing-cert error path; wired into `ci-infra.yml → scripts`. `ci-installer.yml` asserts that both unit files land under `/etc/systemd/system/` and `systemctl is-enabled garda-certs-renew.timer` returns `enabled` after a real install.

- **Why 30 days.** The existing Prometheus `CertificateExpiresSoon` warning fires at <21 days; renewing at <30 days leaves 9 days of head-room so a transient failure (openssl error, disk full) can be retried on the next nightly tick before the operator-visible warning trips. Shorter windows (e.g. 60 d) multiply reload attempts per year without buying extra safety; longer windows eat the head-room.
- **Why daily + `RandomizedDelaySec=4h`.** `-checkend` is cheap (one openssl call), so a daily tick is effectively a daily no-op plus one rotation per year. The 4-hour spread stops the entire GARDA fleet from rotating at 00:00 UTC on the same day, which would turn one bad release of `certs.sh` into a fleet-wide incident window instead of a staggered one.
- **Why not the host-agent (D-114).** The agent's job is `docker compose up`, cosign verify, and GHCR-token rotation. "We can rotate certs" must not depend on "we can pull new images"; they fail independently. The timer owns one responsibility (poll + rotate + reload), reused code from D-129.
- **Why not auto-rollback on reload failure.** PR 3 scope is "fail closed, do not reload with a half-written cert" — the brief routes operator recovery through `make certs-restore-previous` (D-129). Auto-rollback belongs to a later ticket if the field ever needs it; adding it now is logic no incident has demanded.
- **Scope.** PR 3 of 4 for TAQ-10. PR 4 updates the runbook (`docs/`); that work stays with a separate worker to honour the hot-spot rule. Architect brief `~/.orca/bots/architect/memory/garda-secure-tls.md` §2.3 (lines 253–305), §2.4.2 (lines 325–346), §5.2 PR 3 (lines 661–695), and Appendix C "Explain the number" (lines 843–864).
- **References.** `infra/systemd/garda-certs-renew.service`, `infra/systemd/garda-certs-renew.timer`, `infra/scripts/certs-renew-if-due.sh`, `infra/scripts/test-certs-renew-if-due.sh` (all new), `install.sh` (`install_certs_renew` function), `infra/scripts/test-install.sh` (drift check), `.github/workflows/ci-infra.yml` → *scripts*, `.github/workflows/ci-installer.yml` (timer-enabled assertion).
- **Related.** D-128 (TAQ-10 PR 1, nginx upstream allowlist), D-129 (TAQ-10 PR 2, prev/ rollback slot — the rotation path this timer delegates to), D-114 (host-agent, deliberately not folded in), D-120 (same systemd install pattern), D-067 (public-cert ACME flow is unchanged; `acme.sh`'s own 60-day renewal still runs for operators who flipped to it).

### D-131 - Daily anchor through the TAQ-7 notification pipeline (TAQ-22)
- Status: accepted 2026-12-11.

The daily anchor copy of a site's newest signed chain head now ships through the ordinary `notification_log` outbox (D-123 / TAQ-7), not a bespoke mailer. Replaces an earlier draft that wrote one `export_audit` row per attempt and gated the rule to e-mail only.

- **What a rule looks like.** `chain_anchor` is a normal `notification_rules` row: e-mail and/or WhatsApp, like every other event. The old `400 anchor_email_only` gate is gone. The job stages through `Notifier.Stage`; `ListRecipients` already handles enabled and active flags.
- **How a row travels.** `jobs.SendAnchors` runs every ten minutes; for each active site after 06:00 site-local it reads `signed_heads` (newest row per site, bucketed by `sealed_at::date` in the site time zone — TAQ-56) and calls `Notifier.Stage` with the e-mail body (Subject + body + the parsable `-----BEGIN GARDA ANCHOR-----` block) plus a short WhatsApp `TextBody` (site name, local day the anchored record was entered, chain-head hash, the one-line `garda-verify --anchor` command). The worker's normal lane retries (10 s/30 s/2 m/10 m/30 m, then gives up) apply; a day without new signed heads re-sends the same head because the dedupe key `anchor:<site>:<date>` fences it.
- **No-seal day.** When the latest signed head is older than today in the site's zone (a day the signer did not seal), the daily message is still sent and both bodies are prefixed with a loud line that quotes the last known anchor: `No new seal today. Last anchor: <hex-hash> at <sealed_at ISO 8601 site TZ>.` (and an Indonesian equivalent). A silent skip would let an attacker who suppresses the signer also suppress the alarm. Bootstrap exception: a site that was never signed is skipped — there is no last anchor to quote. (Cross-day chain-pointer continuity is out of scope for this PR; filed as a follow-up TAQ.)
- **Audit surface.** No `export_audit` row is written for an anchor delivery; the `notification_log` row is the record of the attempt. A new install-wide `GET /audit/anchor/{site}/{yyyy-mm-dd}` returns the newest signed head of a site on that local day (`site`, `date`, `chain_head_hash`, `sealed_at`, plus the full anchor object `garda-verify` consumes). Middleware: `RequirePlatformAdmin(PlatformAdminRealms)` — platform-admin of a signer realm only.
- **Migration.** None. The earlier draft's migration 022 (widening `export_audit.kind` to include `'anchor'`) is dropped before it reaches a merged install.
- **Why.** TAQ-7 landed one outbox, one retry schedule and one metric namespace for every delivery; bespoke retries and audit rows for one event type grow a second surface to reason about (incident response, metrics, test harness). Reusing the pipeline keeps the operator's mental model flat. WhatsApp was asked for as an operator-facing follow-up to TAQ-22; without the rule-channel gate, "email AND WhatsApp" is one more rule row, not a feature.
- **Trade-off.** The anchor row now gives up after ~43 minutes of normal-lane retries, instead of the 20-hour bridge the bespoke retry gave it. A sustained mail outage will lose a day's anchor rather than catch up at the next hourly retry. The scheduler re-tries the event every day at 06:00, so a lost anchor is always replaced tomorrow with the same or a newer head.
- **Related.** D-123 (TAQ-7 outbox), TAQ-56 (`signed_heads`), D-032 (`PLATFORM_ADMIN_REALMS`).

### D-132 - Tailwind 4 on the web build; CSS entry imports `tailwindcss`, Vite plugin replaces PostCSS wiring ([TAQ-40](https://linear.app/taqyudin/issue/TAQ-40))
- Status: accepted 2026-12-14.

Tailwind 3.4.19 → 4.3.5 on `web/`. `web/src/index.css` now starts with `@import 'tailwindcss';` plus `@config '../tailwind.config.ts';`, and `web/vite.config.ts` loads the new `@tailwindcss/vite` plugin; `web/postcss.config.js` is deleted and `autoprefixer` + `postcss` are removed from `web/package.json`. The existing TypeScript config (custom `gray`/`primary`/`ink`/`paper` scales, status pairs, `@tailwindcss/plugin` that injects the flip variables under `:root, .keep-light` and `:root.dark`) is kept as-is and reached through the `@config` directive — no CSS-first rewrite of the token layer this round.

- **Why `@config` over a CSS-first rewrite.** The JS config carries a runtime `plugin()` call that generates ~110 CSS variables for every Tailwind palette the app flips in dark mode (`FLIP` × `SHADES`). Expressing the same mapping in `@theme` plus `@layer base` would mean either hand-writing the variables (lossy, drift-prone against `tailwindcss/colors`) or a bespoke JS step at build time. `@config` lets the upgrade ship without touching the token system or its `src/lib/tokens.test.ts` contrast check.
- **Why `@tailwindcss/vite` over `@tailwindcss/postcss`.** The Vite project already uses the first-party plugin pattern (`@vitejs/plugin-react`); one path is simpler to reason about and lets us delete `postcss.config.js` and both dev-deps outright. Tailwind 4 includes vendor-prefixing and its own CSS pipeline, so `autoprefixer` and `postcss` have no callers left.
- **Blast radius.** `@tailwind base; @tailwind components; @tailwind utilities;` → `@import 'tailwindcss'; @config '...'`. One unit test (`src/lib/typography.test.ts`) asserted that every `@import` in `index.css` matched `@fontsource/ibm-plex-(sans|mono)/latin-\d{3}\.css`; it now filters for `@fontsource` imports before checking, so the Tailwind entry does not false-positive it. No class renames hit the app; the opacity-stop shorthand the Tailwind-4 codemod flags (`bg-primary-200/80`) is still supported. Verified: `lint`, `typecheck`, `vitest` (405 passing), `build`, `npm run e2e` (208 passing under the production CSP of `vite preview`, run locally with `PW_CHANNEL=chrome`).
- **What stayed out of this PR.** Zod 4 (not installed in this repo — the maintenance.md row is stale and will be dropped in a follow-up), Recharts 3, Flutter next-stable, Redis 8, Grafana 13: each is its own TAQ-40 sub-PR.
- **References.** `web/package.json`, `web/vite.config.ts`, `web/postcss.config.js` (deleted), `web/src/index.css`, `web/src/lib/typography.test.ts`, `docs/maintenance.md`.
- **Related.** D-091 (Node 24 LTS), D-093 (React 19), D-095 (Vite 8).

### D-133 - Payroll rule storage: per-client rows with scope precedence (TAQ-33 PR 1)
- **Status.** proposed.
- **Context.** PRD §FR-PAY needs overtime, night diff, holiday multiplier and shift allowance rules, per client with per-site and per-guard-group overrides. PR 1 lands the data shape, CRUD and admin UI; PR 2 wires the recap compute; PR 3 adds admin overrides + re-seal; PRs 4–5 cover export templates and the template editor (brief: `~/.orca/bots/architect/memory/garda-payroll.md`).
- **Decision.** Table `payroll_rules(id, client_id FK, site_id FK NULL, guard_group_id UUID NULL, rule_kind, params JSONB, valid_from, valid_to NULL, created_by, created_at)`. Strict enum `rule_kind` (`overtime_daily` | `overtime_weekly` | `night_diff` | `holiday_multiplier` | `shift_allowance`) + a per-kind JSONB `CHECK` on `params` so illegal shapes never land. Scope precedence is the fixed order **guard_group > site > client > system_default**; system defaults live in Go (`backend/internal/payroll.SystemDefaults`), so a fresh install with no rows still computes a recap. Uniqueness is three partial indexes (client-level, site-level, guard-group-level) on `(client_id, …, rule_kind) WHERE valid_to IS NULL`, rejecting a second active rule at the same scope. `guard_group_id` is a UUID without FK: the `guard_groups` table ships with a later PR; the column is present now so PR 2+ can seed rules at that scope without a follow-up migration. REST surface: `GET /payroll/rules?site_id=`, `POST /payroll/rules`, `PUT /payroll/rules/:id`, `DELETE /payroll/rules/:id`, admin role per realm, access checked through the site the caller may see; the site's `client_org_id` owns every rule it returns. Web settings tab `PayrollTab` lives under *Notifications* and exposes the five kinds with per-kind form fields plus the three scope choices.
- **Alternatives considered.** `clients.payroll_config jsonb` — rejected: loses row-level precedence, no FK to the group, every edit rewrites one blob (D-098-style tenancy audit gets harder). Extend `sla_targets` — rejected: targets are a flat per-client struct; rules are a vector with scope, so the shape does not fit. Hard-coding system defaults as a row in `payroll_rules` — rejected: adds a magic client UUID and a hidden-ness problem at the SQL level; keeping them in Go makes "no rules set" an explicit branch in `ResolveEffective`.
- **Consequences.** Adding a new rule *kind* is a migration (enum + JSON CHECK); adding a new *rule* of an existing kind is an INSERT the admin UI drives. Money stays int64 rupiah everywhere downstream (brief §6, half-up rounding is CEO TBD 2 for the compute PR); PR 1 stores the JSONB verbatim after a Go-side `ParseParams` normalisation that strips unknown keys. PR 2 will add `scorecard.Collect` integration + `recap_runs` snapshot; the data model above is the one it will read.
- **References.** `backend/migrations/022_payroll_rules.up.sql`, `backend/internal/payroll/`, `backend/internal/handler/payroll.go`, `web/src/pages/settings/PayrollTab.tsx`, D-100 (TAQ-28 recap), D-098 (tenancy audit), D-109 (no employee IDs in recap).

### D-134 - Recap seal: `recap_runs` snapshot + `payroll_close` chain kind (TAQ-33 PR 2)
- **Status.** proposed.
- **Context.** PR 1 landed the `payroll_rules` shape (D-133). PR 2 wires the recap compute (`scorecard.Collect`) and seals each close to the site's hash chain so a past-month export cannot drift silently when rules are later edited. Brief: `~/.orca/bots/architect/memory/garda-payroll.md` §3-4.
- **Decision.** New table `recap_runs(id, client_id FK, site_id FK, period_month DATE, rule_set_hash TEXT, totals_hash TEXT, created_at, closed_at)`. One row per (site, period_month) per close; `client_id` is denormalised for site-less queries. Recap_runs FKs cascade from `client_orgs` and `sites` so a test-harness wipe is still possible. The `record_chain.kind` CHECK grows a fifth value `payroll_close`; `chain_record_site` maps `payroll_close` → `recap_runs.site_id`, and `chain_record_hash` hashes `(id, client_id, site_id, period_month, rule_set_hash, totals_hash)` so a later edit of any of those fails `chain_first_break`, exactly like `attendance` today. New package `backend/internal/payroll` grows `Compute(shifts, rules, holidays, loc) → (lines, Totals)` (pure Go, int64 rupiah, half-up rounding once per column and once per total), `RuleSet.Hash()` (sha256 of sorted canonical rule rows), and a bundled 2026/27 Indonesian holiday set (fixed dates; PR 4 adds the DB-backed `public_holidays`). `scorecard.Collect` calls `payroll.CloseRun` idempotently for past months only — current-month views do not seal, keeping chain growth bounded. Deviation from task text: the handler is `GET /reports/payroll/monthly?site_id=&period=` (not `client_id=`), matching `/reports/attendance/monthly` and the per-site shape chain_append needs. `PayrollLine` is the brief's shape (`BaseHours, OvertimeHours, NightHours, HolidayHours, AllowanceRupiah, GrossRupiah`) rather than the task text's rupiah-only shape, because no base pay rate exists yet and the hour-based breakdown is what the export vendors read. Replay invariant: feeding the same rules at the original `valid_from` reproduces `rule_set_hash` and `totals_hash` byte for byte — covered by `backend/internal/integration/payroll_replay_test.go`.
- **Alternatives considered.** Recap_runs per-client only — rejected: `chain_append` is per-site structurally, so a per-client row would require special-casing `chain_record_site` to accept a NULL site or a bespoke `chain_append_at`. Writing a new row on every `scorecard.Collect` call — rejected: ongoing-month views would amplify chain growth; gating on past-months only keeps one seal per (site, period, rule-set snapshot). Storing the full `rule_set_json` in `recap_runs` for literal replay — rejected: the rows are versioned by `valid_from`/`valid_to`, so reloading them "as of" the period is enough and keeps the row narrow (the brief had it; test-proved unnecessary here).
- **Consequences.** Payroll role is `rolesStaff` (admin + supervisor + HR); `client-readonly` keeps the attendance recap but not pay-sensitive totals (D-109 tightening). PR 3 will add admin overrides + totals-hash advance in the same tx. PR 4 replaces the bundled holiday set with migration 026's `public_holidays` + `client_holidays`.
- **References.** `backend/migrations/023_recap_runs.up.sql`, `backend/internal/payroll/{compute,ruleset,holidays,close}.go`, `backend/internal/repository/recap_run.go`, `backend/internal/handler/payroll_report.go`, D-133 (rule model), D-116 (migration-pair rule), D-071 (signed heads).

### D-135 - Payroll overrides: an admin correction re-seals the recap and stays until the next one (TAQ-33 PR 3)
- **Status.** accepted 2026-12-16.
- **Context.** D-134 seals each payroll close, but an admin must still be able to correct a closed month (a bonus agreed later, a paper timesheet). The correction needs its own audit trail and must not break the seal or the chain.
- **Decision.** `payroll_overrides` records admin corrections; same-tx update of `recap_runs.totals_hash` + `chain_append(payroll_close, override)` keeps the seal and the chain intact. Table (migration 024): `payroll_overrides(id, recap_run_id FK ON DELETE RESTRICT, actor, reason, before_lines, after_lines, created_at)`. `POST /reports/payroll/override {recap_run_id, reason, after_lines}` (admin) locks the `recap_runs` row, reads the current lines, writes the override, updates the hash (same canonical SHA-256 as a close) and chains it. Gross is hashed as the admin set it, not derived from the allowance.
- **Invariant: a corrected month stays corrected until the next override.** `payroll.CloseRun` returns the latest `after_lines` of a month that has an override, for the report and the scorecard alike. Later changes to attendance or payroll rules do not recompute it, and no further run is sealed for it. The returned lines must hash to the sealed `totals_hash`; if they do not, the read fails instead of showing unsealed figures. The report says so through `overridden: true`.
- **What is refused.** 409 `payroll_period_open` while the month has not ended in the site's time zone (a correction would freeze a month still being worked). 409 `override_totals_recompute_failed` when attendance or rules changed since the admin opened the report, so `recap_run_id` is no longer the current run. 400 `override_lines_invalid` for negative or impossible figures, a line of another site, and a guard who is unknown, listed twice or missing: a correction changes figures, not who is in the recap.
- **Migration.** The `record_chain.origin` CHECK of migration 011 gains `'override'`. The down migration narrows it again as `NOT VALID`: existing override entries stay and new ones are refused. Deleting them was considered and is not possible: `record_chain` is append-only by trigger, and removing an entry breaks every later link.
- **Known limit.** Two admins who correct the same run from the same view both succeed, one after the other; the second replaces the first. Both are recorded, and the second's `before_lines` show what it replaced.
- **Web.** `/reports/payroll` (admin, supervisor, HR) shows the recap with an *Override* button for admins. CSV/XLSX export is PR 4.
- **References.** `backend/migrations/024_payroll_overrides.up.sql`, `backend/internal/payroll/override.go`, `backend/internal/handler/payroll_override.go`, `backend/internal/repository/payroll_override.go`, `web/src/pages/reports/payroll/`, D-133 (rules), D-134 (seal), D-109 (client users see no pay figures).

### D-136 - Payroll export: vendor templates, gated on the recap's totals (TAQ-33 PR 4)
- **Status.** accepted 2026-12-16.
- **Decision.** The payroll export engine renders templates with excelize/csv and gates every write on `CompareTotals` returning nil; the totals-invariant is the contract with payroll vendors. `GET /reports/payroll/export` renders into memory, reads the file back, sums every rupiah column (int64) and compares it with the totals the recap is sealed with. A difference is 500 `export_totals_mismatch` with the column and both sums; nothing is sent or recorded.
- **Templates.** `payroll_export_templates(id, client_id, name, format, column_mapping, is_bundled)`, migration 025. `column_mapping` is an array of `{our_field, their_column}` because its order is the column order. Bundled rows (Gadjian CSV, Talenta XLSX) have no client and are offered to all; a CHECK ties the two, so a client's template can never be visible to others by accident. The columns are defaults until a real sample file of each vendor arrives. They leave out "Hari Kerja / Working Days", which a recap line does not hold.
- **Names and employee IDs.** A recap line holds a guard's UUID only. The export adds the name and the employee ID (the NIK column); a guard without one gets an empty cell. Client users cannot export (D-109).
- **Audit.** Reuses `export_audit` (migration 015, TAQ-58), which gains the kind `payroll` and `template_id`; `detail` names the template. The rows show in the *Export audit* report. A payroll file is not signed, so that report shows no signing state for it.
- **Holidays.** `public_holidays` (SKB 3 Menteri 2026 and 2027, collective leave left out) and `client_holidays` (a name adds a day, an empty name opts out; the client's row wins) replace the fixed dates that D-134 kept in Go. A past month with a shift on a newly seeded holiday gets new holiday hours, and a new seal, the next time it is opened; a corrected month (D-135) does not change. Each new year needs a migration with its decree. `client_holidays` has no screen yet.
- **Alternatives considered.** A separate audit table - rejected: one list answers "what left the system". Comparing inside the renderer - rejected: reading the bytes back also catches faults in how cells are written.
- **References.** `backend/migrations/025_payroll_export.up.sql`, `backend/internal/payroll/export/`, `backend/internal/handler/payroll_export.go`, `.github/workflows/ci-e2e-stack.yml` (export on the real stack), D-133, D-134, D-135.

### D-137 - Payroll export templates: bundled rows are read-only, clients keep their own (TAQ-33 PR 5)
- **Status.** accepted 2026-12-16.
- **Decision.** Payroll export templates: bundled rows are read-only in the UI and the server; client templates are per-client admin-editable; delete respects the `export_audit` FK. `POST`, `PUT`, `DELETE` and `GET /payroll/export-templates[/:id]` are for admins who may see a site of the client. Changing a bundled row is 403 `bundled_template_readonly`; the screen offers *Clone* on it instead. Client and format are fixed at creation.
- **Columns.** `column_mapping` stays the ordered array of D-136, not an object keyed by field: JSONB does not keep the order of keys, and the order is the column order of the file. A mapping is refused (400 `template_columns_invalid`) when it is empty, names an unknown field, or repeats a field or a column name.
- **Delete.** A template that a file was exported with cannot be deleted (409 `template_in_use`), because the export audit names it and is append-only. The database refuses it (`ON DELETE RESTRICT`), so a concurrent export cannot slip past a check. A template can still be renamed afterwards: the audit row holds the name used at the time.
- **Web.** *Settings → Payroll rules → Export templates*. In the editor an empty column name leaves the field out of the file. A clone keeps the order of the template it came from; fields added to it follow at the end. Columns cannot be reordered on screen yet.
- **References.** `backend/internal/handler/payroll_template.go`, `CheckMapping` in `backend/internal/payroll/export/types.go`, `web/src/pages/settings/payroll/`, `.github/workflows/ci-e2e-stack.yml`, D-136, D-133.

### D-138 - Reports are shared through the WhatsApp app of the device, not an API (TAQ-65)
- **Status.** accepted 2026-12-16 (owner, 2026-12-07: no WhatsApp API for this).
- **Decision.** Every web report with a file has a *Share to WhatsApp* button, for the roles that see the page. A dialog warns about personal data first. Where the browser can share files (`navigator.canShare`), the file goes to its share sheet. Elsewhere the file is downloaded and `https://wa.me/?text=` opens with the report name, site and period. `wa.me` cannot attach a file, and the dialog says so. No link to a report is created.
- **File.** PDF where the report offers one, otherwise CSV. Chrome refuses `.xlsx` in `share()` although `canShare()` says yes, so an XLSX payroll template always takes the download path. Chrome also refuses a type with a parameter (`text/csv; charset=utf-8`), so the client keeps the bare type.
- **The file is fetched when the dialog opens**, because browsers allow a share sheet only within seconds of a click. A proof pack or payroll file is therefore recorded as exported (D-075, D-136) even when the user then cancels: it did leave the server.
- **Audit.** `POST /reports/share-audit` writes an `export_audit` row of kind `share_whatsapp` (migration 026) before anything is shared: no row, no share. The row says that the user confirmed a share, which report and which period. The browser does not tell which app or chat was chosen, or whether the message was sent. Client users share the reports they see, so this is one of the few writes they may make (allow-listed under D-141).
- **Not covered.** The scorecard and the export log have no file, so no button. The tablet app has no report pages, and its `device` role cannot read reports.
- **References.** `web/src/pages/reports/ShareButton.tsx`, `backend/internal/handler/share_audit.go`, `backend/migrations/026_share_audit.up.sql`.

### D-141 - Client users are read-only on the server, and may download the proof pack (TAQ-26, TAQ-27)
- **Status.** proposed. PR 1 ships the blanked values, the two tests and the sealing change; the proof pack opens with PR 2.
- **Context.** `client-readonly` (D-108) is correctly limited to its sites, but it still receives fraud flags, override
  reasons, staff names and site configuration, and opening the scorecard writes payroll seals.
- **Decision.** No new role or scope. `handler/client_view.go` blanks vendor-internal values for callers without a staff
  role. A test over the route matrix fails on any forbidden value and on any write that is not allow-listed.
  `GET /sites/:id/proof-pack` opens to `client-readonly`; the chain bundle does not. `scorecard.Collect` stops sealing;
  the monthly job and the payroll report still do.
- **Alternatives.** A `client_user` role with a `ClientSites` scope: rejected, it duplicates D-108. Hiding fields in the
  web only: rejected, the API still sends them. Separate `/client` endpoints: rejected, two sets of rules to keep equal.
- **Consequences.** Clients lose fields they see today; say so in the release notes. Amends D-074 (who) and D-134 (when a
  month is sealed). D-066 stands.
- **References.** `handler/scope.go:73`, `handler/reports.go:123`, `scorecard/scorecard.go:193`. Links D-074, D-075, D-094, D-109.

### D-140 - A client company has a brand: three columns on `client_orgs` (TAQ-26)
- **Status.** accepted 2026-12-16. Client/vendor surface PR 4.
- **Context.** Clients should see their own logo, colour and name in the web app and on reports.
- **Decision.** Migration 027 adds `brand_name`, `brand_primary_hex` and `brand_logo_key`. Unrestricted vendor admins set
  them in Settings > Client companies. A client user's `/me` carries the brand when all their visible sites belong to one
  client. PDFs use the brand of the site's client. GARDA's name stays visible.
- **Single-tenant skip rule.** `VENDOR_REALM` is the only gate. While it is empty, `PUT /clients/:id/brand` is not
  registered (404), `/me` says `branding_enabled: false` and carries no brand, the web hides Settings > Client companies,
  and PDFs keep the default header, also when the columns still hold a brand.
- **Alternatives.** A `brand_settings` table: rejected, a one-to-one join for three fields. Choosing the brand by the
  `client_org` claim: rejected, users of a client's own realm have none. Colouring buttons and text: rejected, contrast.
- **Consequences.** An install without `VENDOR_REALM` has no branding. CSV, XLSX, e-mail and the login page are not branded.
- **References.** `017_client_orgs.up.sql:5`, `handler/clients.go:25`, `export/pdf.go:39`. Builds on D-097, D-108, D-113.

### D-142 - Overview of all visible sites: one live query, no cache, vendor staff only (TAQ-31)
- **Status.** proposed.
- **Context.** Vendor staff need open incidents, missed patrols and absent guards of every site in under 2 s for 10 sites.
  Today shows one site at a time.
- **Decision.** `GET /dashboard/sites` runs one aggregate query over the sites in the caller's `Scope`, for `admin` and
  `supervisor`. It takes no site parameter. "Today" is each site's own day. The page `/overview` lists the worst site
  first, grouped by client, and a count opens the existing page for that site. The menu shows it from two sites up.
- **Not for clients.** The design draft also opened it to `client-readonly`. The task for this PR keeps it to vendor staff,
  so the answer may carry staff figures (guard head count, last sealed payroll month) without a client projection.
- **Figures.** Open incidents, absent guards, shifts and running patrols are counted as on Today. SLA breaches are those of
  patrols started today. A payroll month counts as sealed only if that happened after it ended, because opening the payroll
  report also seals a running month.
- **Cost.** Existing indexes are enough. Measured on embedded Postgres 16 with 100 sites and a year of data (146,000 shifts
  and incidents, 438,000 sessions and scheduled patrols), warm cache, on a busy PC: 13 ms at p50 and 21 ms at p95 for 10
  sites, 119 ms and 157 ms for 100.
- **Alternatives.** Scorecard roll-up: rejected, monthly figures without open incidents. Materialized view: rejected, stale
  and not refreshable by the runtime role. Calling `/dashboard/summary` per site: rejected, the design measured it three to
  four times slower.
- **Consequences.** Above 500 ms at p95, add the partial index on open incidents (it brought 100 sites from 119 ms to 38 ms
  in the same test); a cache only after that. A cold cache was not measured.
- **References.** `repository/overview.go`, `handler/overview.go`, `web/src/pages/overview/index.tsx`. Links D-038, D-094,
  D-100, D-104, D-134, D-141.

### D-143 - Client users download the proof pack, with a plain status banner and without flag totals (TAQ-27)
- **Status.** accepted. The owner decided that clients may download packs that are not final or whose chain check failed.
- **Decision.** `GET /sites/:id/proof-pack` is open to `client-readonly` beside `admin` and `supervisor`; `hr` stays out. A
  client's PDF starts with a banner, and the web shows the same one after the download. Red when the status is `failed`: "This
  pack's integrity chain did not verify. Contact your provider." Amber when the month is not over or the status is
  `unsigned_tail` or `not_proven`: "This proof pack covers a period that is not yet final. Figures may change." No banner for
  `signed`, or for `no_activity` in a past month. These packs are allowed because a refusal would hide the problem from the
  party the proof is for; the banner tells them instead. The client's PDF leaves out the warning-flag totals, as D-141 does
  everywhere else. The kept copy (`stored=true`) is a staff PDF with those totals, so it is 403 for a client user.
- **Alternatives.** Signed packs only: rejected by the owner. The same PDF for both sides, flag totals included: rejected, it
  shows clients what D-141 hides; the figures are not signed, so leaving them out does not change what can be checked. A
  client edition of the kept copy: rejected until a client asks, a pack can be made again for any month.
- **Consequences.** A client's download asks the signer for a fresh head, as a staff download does. It writes no chain entry,
  and it is recorded in `export_audit`. Staff packs do not change. The bundle that `garda-verify` needs still comes from staff.
  Amends D-074 (who, and the flag totals).
- **References.** `handler/proofpack.go`, `Compose` in `proofpack/layout.go`, `ProofPackReport.tsx`. Links D-074, D-075, D-108, D-141.

### D-144 - The tablet health beacon is accepted in both shapes for one release (observability PR 1)
- **Status.** accepted. Owner decision 9 in `docs/observability.md`: no forced tablet update.
- **Context.** The app sends `sos_pending` as a bool, `outbox_paused` as the device-denial code the outbox paused on,
  `pin_failures` as `{guard_id: failures since last success}` and `errors` as ErrorLog objects `{at, src, error, stack?}`.
  The backend expected int, bool, int and strings, so `POST /device/telemetry` answered 400 `invalid_body` to every
  beacon from current builds, and the app drops a 400 silently. No beacon from the field was stored.
- **Decision.** `deviceHealth` decodes both shapes into the documented one (`docs/api.md`): bool to 0/1; one of the four
  pause codes the app knows (`device_pending`, `device_revoked`, `device_inactive`, `device_unregistered`) to `true`, any
  other string is rejected; the per-guard map to the sum of its values, because the dashboard shows the total ("Wrong PINs
  (recent)") and guard IDs do not belong in telemetry; an object to its `error` text (compact JSON if it has none).
  Each legacy field adds to `sp_device_beacon_legacy_fields_total{field}` and logs a WARN once per field per process.
  Each stored beacon logs one `device beacon` info line with counts only.
- **Metrics.** `sp_device_beacons_total{realm}` counts stored beacons. `sp_device_outbox_pending_sum{realm}` (the backlog
  last reported by the realm's active tablets, recomputed from `devices.health` on each beacon) replaces the per-device
  gauge `sp_device_outbox_pending{device}` of D-049, whose one series per tablet was never deleted. Realm is the site's
  realm; no device or guard ID is a label. The design's `result=ok|rejected` label on the beacon counter is left out:
  realm only, by owner decision.
- **Lost in the conversion.** Which pause code, which guards, and the entry's `at`, `src` and `stack`. The app's `push`
  field is not part of the contract and is still dropped.
- **Consequences.** Next the app sends the documented shape; once the counter stays at zero across the fleet, a later
  release removes the legacy branches.
- **References.** `handler/telemetry.go`, `mobile/lib/core/services/health.dart`, `docs/observability.md` section 6.1.

### D-145 - Realm in the alert subject, Grafana operator-only, tenancy problems as an in-app ops event (observability PR 4)
- **Status.** accepted. Owner decisions 1, 2 and 8 of `docs/observability.md` (2026-12-19).
- **Decision.** Alertmanager keeps one recipient, `ALERT_EMAIL_TO`; it groups by `[alertname, realm, severity]` and the
  subject ends with `realm <x>` when the alert carries a `realm` label (nothing when it does not). Per-realm routing stays a
  commented pattern. Grafana, Prometheus, Alertmanager, the exporters and the signer publish on `127.0.0.1` or not at all;
  CI (`validate-compose`) fails otherwise. Grafana sets `GF_AUTH_ANONYMOUS_ENABLED=false` and `GF_AUTH_BASIC_ENABLED=true`
  explicitly; nginx gets no Grafana proxy. The Prometheus rule `TenancyDataInconsistent` is removed. `CheckTenancy` (every
  5 minutes, api and worker) now publishes `ops_tenancy_inconsistent` to the platform-admin `ops_alert_rules` while any
  problem exists, once per UTC day (`DedupeKey ops:tenancy_inconsistent:<date>`, idempotent across both processes). Its only
  param is `count`; the problem lines name clients and sites, so they stay in the API log. `sp_tenancy_errors` stays for
  dashboards.
- **Alternatives.** Keep the Prometheus alert beside the event: rejected, the platform-admin fixes it, not the operator
  (decision 8). Send the problem lines in the event: rejected, client names and site ids would leave the app. Raise only on
  a 0 -> N change: rejected, it needs state and is lost on restart; a daily repeat matches `ops_backup_stale`.
- **Consequences.** `GET /notifications/ops-event-types` lists `ops_tenancy_inconsistent`. A box without an ops rule for it
  gets no tenancy notification at all (the log line and the metric remain); runbook §2 says where to subscribe.
- **References.** `jobs/tenancy.go`, `notification/notifier.go`, `infra/alertmanager/alertmanager.yml.tmpl`,
  `infra/docker-compose.ops.yml`, `.github/workflows/ci-infra.yml`. Links D-027, D-030, D-144.

### D-146 - Log hygiene: client IP only on 401/403/429 lines, 10 x 50 MB app log cap (~16 days), audit write failures counted
- **Status.** accepted (owner decisions 3, 5 and 6 in `docs/observability.md`, 2026-12-19).
- **Decision.** The API request log keeps the client `ip` only on 401, 403 and 429 lines (UU PDP: an IP is personal data;
  those lines are the ones a security investigation needs). api and notification-worker log to json-file with a size cap of
  10 x 50 MB, about 16 days at one realm's volume; json-file has no time-based expiry, and the owner accepted this cap for
  UU PDP on 2026-12-19. Other services keep 10m x 5. A failed `audit_log` insert increments `sp_audit_write_failures_total`
  besides the error line; the request still succeeds. `audit_log` stays append-only by the trigger from migration 005; no
  hash chain. Release APKs are built with `--obfuscate --split-debug-info`; CI keeps the Dart symbols and the R8
  `mapping.txt` as artifacts next to the APK (90 days), and vendor staff symbolicate crashes with them, never the customer box.
- **References.** `middleware/logger.go`, `middleware/audit.go`, `metrics/metrics.go`, `infra/docker-compose.app.yml`,
  `.github/workflows/ci-mobile.yml`. Links D-030.

### D-147 - Payroll rule kinds the recap never applied are removed: `overtime_weekly`, `holiday_multiplier` (TAQ-81)
- **Status.** accepted (owner authorised removing dead code, 2026-12-19).
- **Context.** D-133 stored five rule kinds; the compute of D-134 reads only `overtime_daily` (threshold), `night_diff`
  (window) and `shift_allowance`. A weekly-overtime or holiday rule could be saved, was part of `rule_set_hash`, and changed
  no figure: holiday hours come from the holiday calendars (D-136) whether or not a rule exists.
- **Decision.** The API, the settings tab and the database accept the three applied kinds only (400 `payroll_rule_kind` for
  the others). Migration 028 deletes the rows of the two kinds and narrows the `rule_kind` CHECK. A unit test fails when a
  kind in `payroll.Kinds` has no effect on the recap.
- **Consequences.** No pay figure changes. A client that had such a row gets a new `rule_set_hash`, and so a new seal, the
  next time a month is closed, as after any rule delete. Weekly overtime or a holiday multiplier comes back as a new kind
  together with the compute that applies it. The multipliers of `overtime_daily` and `night_diff` are still stored and not
  applied (no base pay rate yet, D-134); they stay, because their kinds are applied.
- **References.** `backend/migrations/028_payroll_rule_kinds.up.sql`, `backend/internal/payroll/{payroll,ruleset}.go`,
  `TestEveryAcceptedRuleKindIsApplied` in `backend/internal/payroll/compute_test.go`, D-133, D-134, D-136.

### D-148 - chain_verify checks each site against the signer's own record (TAQ-118)
- **Status.** accepted (2026-12-19).
- **Decision.** Deleting every `signed_heads` row of an intact site made the hourly `chain_verify` report it `unproven`, never a
  break. The signer now serves `GET /heads/latest` (internal network only): the newest head per site from its authenticated
  record on its volume, leaving out heads younger than `3 x SIGNER_INTERVAL + 30 s`, and 503 until its first tick ran (that
  tick repairs a head lost between the file append and the insert). The worker fetches it once per run through
  `signer.Client` (`SIGNER_URL`) and passes it to `signer.Verify` as `Local`, so a head the signer recorded and the database
  lacks is `broken` and sets `sp_chain_break_detected`. The signing key stays out of the worker (no `signer_keys` mount).
  Per site: a proven break is `broken`; else, when the record could not be fetched, `error`; else `valid` or `unproven`.
  No `SIGNER_URL` keeps the old behaviour.
- **Not covered.** Deleting older rows while each site's newest head survives (the newest head plus intact links prove the
  prefix; `reconcile` still refuses with `ErrHeadsLost`); an attacker controlling both the database and the signer
  volume (offline anchoring, TAQ-22); a deletion of a head inside the grace window until the next hourly run.
- **References.** `signer/client.go` (`LatestHeadsHandler`, `Client.LatestHeads`), `signer/highwater.go` (`Latest`),
  `jobs/chainverify.go`, `cmd/signer/main.go`. Links D-071, TAQ-71.

### D-149 - Client types are generated from the Go wire types, with a shared golden pair (TAQ-94, TAQ-104)
- **Status.** accepted (2026-12-19).
- **Context.** The tablet built request bodies as untyped maps and the web hand-wrote mirrors of Go models
  (`ClientOrg` had already lost `site_count`). Nothing failed when the two sides drifted.
- **Decision.** `backend/cmd/apigen` reads the compiled Go types through `reflect` (no new module, no annotations)
  and writes `mobile/lib/shared/models/wire.g.dart` from `internal/wire.Tablet` and `web/src/types/generated.ts`
  from an explicit root list. It refuses shapes it cannot express (`any`, custom JSON marshalling, non-string map
  keys, `,string`, duplicate type names). Tablet bodies are named structs in `internal/wire`; the handler decodes
  into them leniently and keeps its own validation, which stays the trust boundary. `TestGoldenContracts` pins each
  body's Go encoding in `testdata/api_contracts/<Type>{,.min}.json`; `mobile/test/api_contract_test.dart` checks
  each golden round-trips through the generated Dart class. CI runs `go run ./cmd/apigen -check`. The outbox still
  persists `Map<String, dynamic>`, so rows queued by older app versions send unchanged.
- **Consequences.** Adding a field to a wire type without regenerating fails CI; adding one without a golden value
  fails the Go test. A nil Go slice is typed `T[] | null` in TS. First step: `ClockInBody` and `ClientOrg`; the other
  tablet bodies and web types follow in later PRs.
- **References.** `backend/cmd/apigen`, `backend/internal/wire`, `backend/README.md` (Contracts),
  `.github/workflows/ci-backend.yml`.

### D-150 - Handlers return their error; one renderer writes the response (TAQ-76)
- **Status.** accepted (2026-12-19).
- **Context.** Each handler called `h.fail(c, err)` and the Fiber `ErrorHandler` shaped errors that escaped on its own,
  with two copies of the 5xx body and log line.
- **Decision.** A handler (or route middleware) just `return`s its error. `renderError` in `handler/handler.go` is the only
  renderer: `service.Error` with its status, code and field; repository not-found and pg constraint errors; Fiber 4xx with a
  fixed text; anything else a logged 5xx with the generic body and the request id. It runs as the innermost `/api/v1`
  middleware (`renderErrors`), so audit, the auth-failure limit and tablet sync see the final status; the app
  `ErrorHandler` calls it for everything else. Bodies with extra fields (`retry_after`, `attempts_left`, `reason`, ...)
  are still written by their handler. Status codes and bodies are unchanged; golden tests pin one per status class.
- **References.** `backend/internal/handler/{handler,app}.go`, `backend/internal/handler/error_render_test.go`.

### D-151 - One typed verdict for chain verification (TAQ-72)
- **Status.** accepted (2026-12-19).
- **Decision.** `backend/internal/verdict` holds the one result type of a chain check: `Verdict{Reason, Seq, Detail, Err}`,
  whose `Outcome()` (`valid` | `broken` | `unproven` | `error`) is derived from the reason (`chain`, `head`, `stale` ->
  broken; `unsigned` -> unproven; `check`, `head_source` -> error; empty -> valid). `repository.FirstChainBreak`,
  `repository.VerifyChain`, `signer.Verify` and `signer.Client.LatestHeads` return it; `chain_verify` writes
  `string(v.Outcome())` as the `result` label. `repository.ChainBreak`, `signer.HeadBreak` and
  `signer.Status{Broken,Unsigned,Stale}` are removed. A unit test reads the reasons from the package source and fails when
  one has no metric mapping.
- **Not changed.** Metric names, label values and gauge semantics; the `/heads/latest` and `/sign` wire; the signing
  refusals of `SignSite`/`Bootstrap` (`ErrLowerSeq`, `ErrConflict`, `ErrPastRewritten`, `ErrBrokenLinks`, `ErrNoChain`,
  `ErrHeadsLost`, `ErrKeyNotInRing`) stay `error` sentinels: they refuse an operation rather than judge a chain, and
  `errors.Is` reads them at the signer's HTTP status (`ErrNoChain` -> 404), its health (`ErrHeadsLost`) and startup.
  `stale` stays a break, as `VerifyChain` already classified it. `signer verify` prints `SIGNED HEAD <OUTCOME> (<reason>)`.
- **References.** `internal/verdict/verdict.go`, `TestChainVerdictMetricLabels` in `internal/jobs/chainverify_test.go`.
  Supersedes the `ChainBreak.Unproven` flag of TAQ-71; links D-148.

### D-152 - The backend owns tunable defaults; compose and .env.example do not repeat them (TAQ-106)
- **Status.** accepted (2026-12-19).
- **Context.** About 47 backend defaults lived in Go, as `${VAR:-default}` fallbacks in the compose files, as active
  lines in `infra/.env.example` and as zero-value fallbacks in `jobs` and `notification`. `gen-env.sh` copies
  `.env.example` into each server's `.env`, so a later default change never reached an installed server, and the copies
  had drifted (`TRUSTED_PROXIES` ignored a custom `SP_DOCKER_SUBNET`; a compose comment listed 4 rate limits for 5 vars).
- **Decision.** `config.Defaults()` (env name -> value) is the only copy; `Load` reads every tunable through it
  (env, else default; empty = unset), and `cmd/signer` takes `SIGNER_INTERVAL` from it. Compose passes a tunable as a
  key without a value (`LOG_LEVEL:`): set in `.env` = passed, unset = absent, so the backend default applies (no empty
  string, no compose warning). `.env.example` shows tunables as `# NAME=default`. The scheduler and notifier read the
  loaded config without fallbacks; `BACKUP_TIMEOUT=0` still means the default, now decided in `Load`. Deployment
  facts the stack sets on purpose stay: `MINIO_PUBLIC_USE_SSL`, `MINIO_BUCKET_*`, `BACKUP_TZ` (other services read them),
  `TRUSTED_PROXIES` (now `${SP_DOCKER_SUBNET}`), `PORT`, `WORKER_HTTP_ADDR`, `WORKER_SHUTDOWN_TIMEOUT`.
  `TestNoFrozenDefaults` fails when `.env.example` or a compose file sets any other key of `Defaults()`, or documents
  a different value.
- **Consequences.** No effective value changes on a fresh install. Existing servers keep their frozen `.env` lines
  until an operator deletes them (release notes). The zero-value option defaults of `db`, `kcadmin` and `fieldauth`
  stay: production passes loaded values, integration tests rely on them, and an explicit `0` in the environment
  reaches them.
- **References.** `backend/internal/config/{defaults,defaults_test}.go`, `infra/docker-compose.app.yml`,
  `infra/.env.example`, `docs/release-notes.md`.

### D-153 - The tablet sends the documented health beacon (TAQ-94 PR 5)
- **Status.** accepted (2026-12-19).
- **Decision.** `wire.TelemetryBody` is the documented `POST /device/telemetry` body; apigen generates its Dart class and
  `HealthBeacon.payload()` returns it. The app does the D-144 conversions itself: `outbox_paused` is `true` when the outbox
  paused (the code stays on the device), `sos_pending` is the count of pending SOS rows (`Outbox.sosPendingCount`),
  `pin_failures` is the total (guard IDs stay on the device), `errors` are the text of the last 10 ErrorLog entries cut to
  500 characters, `db_key_reset` is `true` or absent, and null timestamps are left out. The undocumented `push` field is no
  longer sent; `PushService.beaconStatus`, its only producer, is removed.
- **Not changed.** What the server accepts: `deviceHealth` still decodes both shapes, with the same validation, stored JSON,
  metrics, alerts and panels. A reflect test keeps its JSON fields equal to `wire.TelemetryBody` while both exist, and
  `TestBeaconTypedGoldenIsDocumentedShape` checks the TelemetryBody goldens store as sent without touching a legacy branch.
- **Consequences.** New builds no longer add to `sp_device_beacon_legacy_fields_total`. Once it stays at zero across the
  fleet, a backend-only PR decodes into `wire.TelemetryBody` and deletes the four legacy types (D-144).
- **References.** `backend/internal/wire/telemetry.go`, `backend/internal/handler/telemetry_test.go`,
  `mobile/lib/core/services/health.dart`, `mobile/test/health_beacon_test.dart`. Links D-144, D-149.

### D-154 - Every Prometheus alert has a catalogue section and a runbook_url to it (TAQ-115)
- **Status.** accepted (2026-12-19).
- **Decision.** `docs/alerts.md` is the one place that says, per alert, what it means, who it pages, what to check first,
  how to acknowledge it and what resolved looks like; it links runbook sections instead of copying them. Each alert is a
  `### <AlertName>` heading. Every rule in `infra/prometheus/alerts.yml` carries
  `annotations.runbook_url: https://github.com/mikbalt/garda-secure/blob/init/docs/alerts.md#<alertname lower-cased>`;
  rules that share a name (critical and warning burn rates) share the section. `infra/scripts/check-alert-catalogue.py`
  (stdlib only) fails when a rule has no section, a `###` section has no rule, or a `runbook_url` is missing or points
  elsewhere. It runs as job *Alert catalogue* in `ci-text.yml`, so docs-only PRs run it too, next to a step that proves
  it fails on a broken copy.
- **Consequences.** A new or renamed alert needs its section in the same PR. `alerts_test.yml` lists the `runbook_url`
  in `exp_annotations`, because promtool compares annotations exactly.
- **References.** `docs/alerts.md`, `infra/scripts/check-alert-catalogue.py`, `.github/workflows/ci-text.yml`,
  `infra/prometheus/alerts.yml`, `infra/prometheus/alerts_test.yml`.

### D-155 - Per-kind outbox rules live in an OutboxPolicy registered by the feature layer (TAQ-95)
- **Status.** accepted (2026-12-19).
- **Context.** The mobile `Outbox` (`core/database/sync_service.dart`, D-024) branched on `kind` strings for the SOS
  backoff, the SOS never-park rule, the SOS `fired_at` repair on `timestamp_out_of_range`, the `sosPending` count and
  a `(kind, code)` replay table that also rewrote queued clock-out bodies. A new field action meant editing the core
  queue, and a typo in a kind compiled and silently fell back to the generic handling.
- **Decision.** `OutboxPolicy` (core) has four hooks with the generic behaviour as defaults: `backoff(attempts)`,
  `neverPark`, `repairRejected(op, e)` (never-park items only) and `alreadyDone(op, e, outbox)`. `Outbox` takes
  `policies` (kind -> policy) and consults it; it never branches on kind. `fieldOutboxPolicies`
  (`features/outbox_policies.dart`) registers all 11 kinds. `enqueue` throws `ArgumentError` for an unregistered
  kind; a stored row whose kind has no policy (only possible across app versions) keeps the generic handling it had.
  `Outbox.replaceBody` lets the clock-in policy rewrite later clock-outs. `sosPendingCount`/`sosPending`/`sosFailed`/`sosRejected`
  keep their names and now mean "never-park items".
- **Consequences.** No retry, expiry or classification change (`outbox_policy_test.dart` pins all kinds). Priority 0
  stays a caller choice in `FieldActions`, separate from `neverPark`.
- **References.** `mobile/lib/core/database/sync_service.dart`, `mobile/lib/features/outbox_policies.dart`,
  `mobile/test/outbox_policy_test.dart`.

### D-054 - Push notifications, part 1 of 4 (backfilled, text lost)
- **Status.** accepted 2026-10-14; entry backfilled 2026-12-19 (TAQ-114). PROGRESS.md credits the push work (merges
  60141be and ea33a13, migration 008) to "D-054..D-057", but the four entries were never committed, and the header of
  this file later called the numbers unused. Which part of the push decision each of D-054 to D-056 held cannot be
  recovered from the repo; D-057 holds what the code and later entries show, for all four.

### D-055 - Push notifications, part 2 of 4 (backfilled, text lost)
- **Status.** accepted 2026-10-14; entry backfilled 2026-12-19 (TAQ-114). See D-054 and D-057.

### D-056 - Push notifications, part 3 of 4 (backfilled, text lost)
- **Status.** accepted 2026-10-14; entry backfilled 2026-12-19 (TAQ-114). See D-054 and D-057.

### D-057 - Push notifications: Web Push for the dashboard, FCM for tablets (backfilled)
- **Status.** accepted 2026-10-14; entry backfilled 2026-12-19 (TAQ-114) from the code, PROGRESS.md and the entries
  that cite it (D-058, `mobile/lib/core/services/push_service.dart`). The original rationale was not recorded; nothing
  below is new.
- **What shipped.** Web Push (VAPID) to the dashboard, with subscriptions, per-user preferences, the Notifications page
  and a service worker; an FCM sender for tablets; `sos_unacknowledged` reminders and the `attendance_review`,
  `device_pending` and `device_unhealthy` events; on the tablet an FCM client with local notifications and push-aware
  polling. Migration 008 holds subscriptions, preferences, device push tokens and SOS escalations. Code:
  `backend/internal/push/` (`webpush.go`, `fcm.go`), `mobile/lib/core/services/push_service.dart`.
- **FCM contract.** The backend sends through the FCM HTTP v1 API addressed by registration tokens; the tablet keeps
  `getToken()` until the backend contract moves to Firebase Installation IDs (D-058, docs/maintenance.md).
- **Toolchain.** The tablet app was pinned to Flutter 3.24 together with D-039; D-058 replaced those pins with
  Flutter 3.47.

### D-111 - No web trigger for update or restore (TAQ-37 part 2; never merged, superseded by D-112)
- **Status.** superseded by D-112. Written 2026-12-09 in PR #130, which was closed unmerged; entry backfilled
  2026-12-19 (TAQ-114) so the citations in D-112 resolve. A second draft also numbered D-111 (TAQ-25 client company
  screens) landed as D-113.
- **What it proposed.** With no owner answer on TAQ-37 part 2, adopt the recommendations of
  [docs/design-taq-37-update-restore.md](docs/design-taq-37-update-restore.md): A = 0, the status page only and no web
  trigger for updates (D-099); B = no restore button; C = public release images, so a host needs no long-lived registry
  token; D = the status page keeps asking `api.github.com` for the newest tag.
- **Why it did not ship.** The owner answered A = 2 (host agent), B = No, C = Private and D = Yes; D-112 records those
  answers and the host-agent design is [docs/design-taq-37-host-agent.md](docs/design-taq-37-host-agent.md).

### D-123 - Live SMTP and WhatsApp delivery smoke in CI, gated on secrets (TAQ-7)
- **Status.** accepted 2026-12-11 (PR #148, which cited D-123 without adding the entry); entry backfilled 2026-12-19
  (TAQ-114) from that PR and its files.
- **Decision.** A `smoke` job in `.github/workflows/ci-backend.yml` runs `backend/internal/notification/smoke_test.go`
  (build tag `smoke`, so the normal unit run never touches it). It drives the registered `email` and `whatsapp` channels
  and `settings.Channels` against a real SMTP server and the Meta WhatsApp Cloud API. Each half runs only when its own
  secrets are set (`SMTP_SMOKE_*`, `WA_SMOKE_*`); without them it is skipped and the job passes. No new config path,
  provider or dependency. docs/runbook.md section 4 links the live checklist.
- **Context.** The delivery pipeline (outbox, SOS lane, retries, SMTP and WhatsApp Cloud API, the SOS, missed-SLA and
  monthly-recap triggers) already shipped under D-026 to D-030 and D-051; TAQ-7 only lacked a run against real
  providers. D-131 sends the daily anchor through this pipeline.

### D-156 - Chain verification runs hourly per site; SLOs are API 99.5 % and SOS 99 % within 60 s (observability)
- **Status.** accepted. Owner decisions 4 and 7 of `docs/observability.md` (2026-12-19), the two that D-144 to D-146 do
  not record. Entry written 2026-12-19 (TAQ-114); both are already built.
- **Chain verification.** The worker's `chain_verify` job runs every hour (`backend/internal/jobs/scheduler.go`) and
  checks every active site from its newest signed head (D-148). Revisit the interval if
  `sp_job_runs_total{job="chain_verify"}` run time goes above 5 minutes. Metrics name the realm only (section 10).
- **SLOs.** API availability: 99.5 % of requests (probes excluded) without a 5xx over 30 days. SOS delivery: 99 % of
  sends within 60 s of the SOS over 30 days. `infra/prometheus/alerts.yml` (`securepatrol-slo`, burn-rate alerts
  `APIAvailabilityBurnRate` and `SOSDeliveryBurnRate`, tested in `alerts_test.yml`) and the Overview dashboard's error
  budget panels use these numbers.
