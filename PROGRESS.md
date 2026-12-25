# Progress

Claim board for all agents (CLAUDE.md, Coordination protocol). Open work, findings
and follow-ups live in Linear (team TAQ, linear.app/taqyudin), not here.

Agent tag format: `<pc-or-user>/<short-name>`, e.g. `muhamhad-pc1/claude`.

## In progress

| Task | Agent | Since | Notes |
|---|---|---|---|
| TAQ-94/104: apigen + wire types + golden contract. PR 1 (#208, merged): `ClockInBody`, `ClientOrg`. PR 2 (`mikbalt/taq-94-tablet-bodies`): the other 12 tablet bodies. Next: PR 3 the other web types, PR 4 coverage gates. PR 5 (`mikbalt/taq-94-telemetry-beacon`): the app sends the typed telemetry beacon (D-153); the backend still accepts both shapes until `sp_device_beacon_legacy_fields_total` stays at zero. Left out on purpose: SOS ack, media | `mikbalt/taq-94-tablet-bodies` | 2026-12-19 | D-149 |

## Migration numbers

Next free: **033**. Reserve it here with your claim; pushed ones are in `backend/migrations/`.

## Done

One line per merged task. Rows without a `#PR` were pushed straight to `init` and cite the commit.

| Date | Task | Decision | PR |
|---|---|---|---|
| 2026-12-22 | Item 276: mutation gate CI job (tests/mutations/<TAQ-n>/*.patch must fail their target), advisory through 2027-01-05 | D-176 | #271 |
| 2026-12-24 | TAQ-164: one `FieldActor` for tablet and guard phone requests; the parallel phone checks from #293 (`GetPhone`, `FieldSource`, phone branches in the guard middleware) are gone. No behaviour change | D-203 | #296 |
| 2026-12-24 | TAQ-162 cleanup: a revoked tablet is no longer re-activated (409 `device_revoked`, "Re-activate" button gone); it pairs again by QR as a new device. Pairing audit rows are named `pair_issue`, `pair_redeem`, `pair_approve`, `pair_reject`, `pair_revoke` | D-202 | #295 |
| 2026-12-23 | TAQ-163: the guard phone works offline: patrol records and SOS queue in an IndexedDB outbox and replay in order (SOS first) with client ids; the PIN is checked offline against the guard's own bcrypt hash (records flagged `guard_unverified`); a `/jaga/` service worker keeps the shell, routes and roster; install prompt; WASM QR fallback; damaged-QR photo | D-201 | #294 |
| 2026-12-23 | TAQ-158: a guard QR ("Pasang HP satpam") pairs the guard's own phone as a PWA (`jaga.html`) after Setujui; the phone gets a session cookie, opens with the guard's PIN and may patrol and send SOS only; a new pairing replaces the guard's old phone (migration 032) | D-200 | #293 |
| 2026-12-23 | TAQ-157: a tablet pairs by scanning a site QR from "Pasang tablet"; the issuer taps Setujui within 5 min and the tablet gets an offline token (migration 030, `POST /pair/redeem`); registration, the pending status, tablet accounts and the bundled private CA are gone (migration 031, D-195) | D-199 | #290 |
| 2026-12-23 | TAQ-156 (folds TAQ-136): install.sh is non-interactive (flags or GARDA_*, secrets from files), checks public DNS, gets Let's Encrypt before the stack starts, creates the owner's realm-admin account once; exit 0/1/2; private CA removed (dev-certs for localhost only) | D-198 | #291 |
| 2026-12-23 | TAQ-160 (folds TAQ-150): "Cetak stiker QR" on the site card downloads an A4 PDF of the site's active checkpoints, grouped by route, each sticker with "Berlaku sampai <date>"; the per-route QR sheet shows the expiry too | D-193 | #289 |
| 2026-12-23 | TAQ-161: Pengaturan has four buckets (Lokasi & Perangkat, Peringatan, Perusahaan, Sistem) with pages as tabs at /settings/<bucket>/<page>; old ?tab= links redirect for one release | D-192 | #288 |
| 2026-12-23 | TAQ-159: Keycloak login uses the GARDA theme (placeholder wordmark until TAQ-50, "Masuk ke GARDA"), Indonesian only; `en` dropped from client realms | D-191 | #286 |
| 2026-12-22 | TAQ-144/149: "Gaji kotor", the payroll report, payroll rules and the monthly seal go (migration 029); "Rekap jam kerja" lists hours per shift and exports an Excel CSV | D-190 | #284 |
| 2026-12-22 | TAQ-140: integration tests build garda-verify with `.exe` on Windows | D-179 | #274 |
| 2026-12-22 | TAQ-147, TAQ-152, TAQ-153, TAQ-154: Indonesian notification dates and Keycloak login, `--ghcr-token` in the install doc, SOS card at 390 px | D-189 | #283 |
| 2026-12-22 | TAQ-146: the delivery log stores a reason code; a failed WhatsApp send reads "Pengiriman WhatsApp gagal. Coba lagi atau hubungi vendor."; vendor WhatsApp token setup in install.md | D-187 | #281 |
| 2026-12-22 | Onboarding: setup checklist merged into the wizard (alerts + shift steps, every guard needs a PIN); /setup redirects | D-188 | #282 |
| 2026-12-22 | TAQ-137: unit tests stamp jsdom animation frames with performance.now(); WeeklyChart no longer times out under load | D-183 | #277 |
| 2026-12-22 | TAQ-155: the debug APK CI job caches Gradle dependencies, so Maven Central's 429 stops failing it | D-184 | #278 |
| 2026-12-22 | TAQ-145: the setup wizard's *Buat lokasi* no longer blanks the page and loops `GET /clients` when client companies are off | D-186 | #280 |
| 2026-12-22 | TAQ-148: home "Perlu tindakan" card shows the open SOS instead of "Semua aman" | D-185 | #279 |
| 2026-12-22 | TAQ-138: the dashboard backs off its live patrol poll while the socket is up | D-180 | #275 |
| 2026-12-22 | TAQ-142: the demo mock deactivates a deactivated guard's templates and drops their shifts past the 24 h SOS bound | D-181 | #276 |
| 2026-12-22 | TAQ-98: one push refresh table and executor; push_service.dart split into message, platform and service | D-182 | #239 |
| 2026-12-22 | TAQ-139: demo sites seed a scan radius | D-178 | #273 |
| 2026-12-22 | TAQ-141: docs/api.md names the 409 `shift_has_attendance` code on PUT and DELETE /shifts/:id | D-177 | #272 |
| 2026-12-22 | TAQ-119: hide the Audit menu item from a site-limited admin | D-172 | #265 |
| 2026-12-22 | TAQ-133: the site form edits the scan radius | D-173 | #266 |
| 2026-12-22 | TAQ-131: the Patrol page owns the live socket; its badge poll backs off while it is up | D-174 | #269 |
| 2026-12-22 | TAQ-132: realm-wide log and audit rows use their own site's time zone | D-175 | #270 |
| 2026-12-22 | TAQ-125: updateShift checks for attendance inside its transaction, under the shift row lock | D-171 | #268 |
| 2026-12-22 | TAQ-123: deactivating a guard deactivates their templates and removes shifts past the 24 h SOS bound | D-170 | #267 |
| 2026-12-22 | TAQ-120: the printed-command proof pack test reads the last page, not page 3 | D-169 | #264 |
| 2026-12-22 | TAQ-121/128/130: unattended off-site runs never restic init; the bundle reads the live .env; e2e off-site guards + restic restore manifest | D-168 | #259 #263 #261 |
| 2026-12-22 | TAQ-129: OffsiteMetricMissing absent() alert, warning 1 h / critical 2 h | - | #262 |
| 2026-12-22 | TAQ-126: POST /sos skips the generic auth-failure and write limiters | D-167 | #258 |
| 2026-12-22 | TAQ-122: tablet cancels an SOS alarm only after the server confirms the ack | D-166 | #254 |
| 2026-12-22 | TAQ-124: nginx admin allow-list denies the stack subnet first; 172.16.0.0/12 out of the default | D-165 | #256 |
| 2026-12-22 | TAQ-127: drop the dead platform-admin grant on device reset | - | #255 |
| 2026-12-22 | TAQ-7 follow-up: CI live-send smoke job removed; pre-release scripts/smoke-alerts.sh | D-164 | #253 |
| 2026-12-20 | TAQ-107: probes not counted at the metrics source; one SLI ratio per window; SLO budgets as a rule | D-163 | #238 |
| 2026-12-20 | TAQ-117: split runbook.md into task-scoped docs/ops pages, one symptom table | - | #245 |
| 2026-12-20 | TAQ-111: edge includes the SPA CSP from web/nginx-security-headers.conf, no copy | - | #242 |
| 2026-12-20 | TAQ-88: per-channel delivery routes replace the isPush branches | - | #240 |
| 2026-12-20 | TAQ-109: one stack start sequence in scripts/up.sh | - | #235 |
| 2026-12-20 | TAQ-108: move ci-e2e-stack shell into a linted script, boot with make up | - | #236 |
| 2026-12-20 | TAQ-100: web API calls and query keys in api/resources (8 PRs) | D-158..D-161 | #223 #228-#234 |
| 2026-12-19 | TAQ-77: idempotent insert-or-get on every tablet write | D-157 | #225 |
| 2026-12-19 | TAQ-114: docs/observability.md, D-number and doc-path lint | D-156 | #220 |
| 2026-12-19 | TAQ-95: per-kind OutboxPolicy, remove kind branches | D-155 | #218 |
| 2026-12-19 | TAQ-101: merge OpsRulesTab + RulesTab into RuleBoard | - | #221 |
| 2026-12-19 | TAQ-115: single catalogue + runbook_url wiring + log-cap fix | D-154 | #219 |
| 2026-12-19 | TAQ-113: DECISIONS.md split into docs/decisions/ with generated index | - | #222 |
| 2026-12-19 | TAQ-92: split signer_test.go + trigger-safe harness helper | - | #215 |
| 2026-12-19 | TAQ-72: unify chain verdict vocabulary | D-151 | #211 |
| 2026-12-19 | TAQ-106: backend owns tunable defaults | D-152 | #210 |
| 2026-12-19 | TAQ-118: signed_heads deletion treated as break | D-148 | #206 |
| 2026-12-19 | TAQ-93: repair mojibake in templates and docs, CI guard | - | #203 |
| 2026-12-19 | TAQ-81: drop unapplied rule kinds | D-147 | #205 |
| 2026-12-19 | TAQ-71: chain_verify broken vs unproven classification | - | #204 |
| 2026-12-19 | Observability 4/5: realm in alert subject, operator-only Grafana | D-145 | #200 |
| 2026-12-19 | Observability 3/5: API and SOS SLO burn-rate alerts | - | #196 |
| 2026-12-19 | Observability 1/5: accept both tablet beacon shapes for one release | D-144 | #199 |
| 2026-12-16 | Tailwind 4 channels() status colours fixed app-wide (regression of #163) | - | #190 |
| 2026-12-16 | Client/vendor PR 2: open to client-readonly with status banner | D-143 | #186 |
| 2026-12-16 | Client/vendor PR 4: per-client branding, gated on VENDOR_REALM | D-140 | #188 |
| 2026-12-16 | Client/vendor PR 3: live aggregate overview page | D-142 | #189 |
| 2026-12-16 | #182 follow-up: staff chain-write test, poppler-utils in Test job | - | #187 |
| 2026-12-16 | TAQ-65: share reports to WhatsApp from the browser | D-138 | #181 |
| 2026-12-16 | TAQ-42 Lane B PR 2: tablet clock-in, outbox, SOS, info on Graphite | D-121 | #185 |
| 2026-12-16 | Client/vendor PR 1: strip vendor fields + stop readonly chain writes | D-141 | #182 |
| 2026-12-16 | TAQ-9: Firebase FCM push setup | - | #180 |
| 2026-12-16 | TAQ-33 follow-up: allow HR and supervisor to export payroll | - | #179 |
| 2026-12-16 | TAQ-33 PR 5: edit a client's payroll export templates | D-137 | #178 |
| 2026-12-16 | TAQ-33 PR 4: export a payroll month as a vendor file | D-136 | #177 |
| 2026-12-16 | TAQ-33 PR 3: admin override of a closed recap + payroll report page | D-135 | #175 |
| 2026-12-14 | TAQ-33 PR 2: recap compute + rule-set snapshot + payroll_close seal | D-134 | #168 |
| 2026-12-14 | TAQ-40 PR 7: Grafana 12.4.16 -> 13.4.0 | - | #173 |
| 2026-12-14 | TAQ-40 PR 6: Redis 7.4.12 -> 8.6.10 | - | #171 |
| 2026-12-14 | TAQ-40 PR 5: Recharts 2.15.4 -> 3.11.3 | - | #169 |
| 2026-12-14 | TAQ-40 PR 4: Flutter 3.47.7 -> 3.50.3 | - | #166 |
| 2026-12-14 | TAQ-33 PR 1: rule model + CRUD + settings tab | D-133 | #165 |
| 2026-12-14 | TAQ-40 PR 3: Tailwind 3.4.19 -> 4.3.5 | D-132 | #163 |
| 2026-12-14 | TAQ-39: operator and maintenance guide EN + ID | - | #161 |
| 2026-12-14 | TAQ-22: daily anchor hash by email | D-131 | #128 |
| 2026-12-11 | TAQ-10 PR 4: TLS rotate-leaf, rotate-CA, locked-out | - | #159 |
| 2026-12-11 | TAQ-10 PR 3: systemd renew timer | D-130 | #157 |
| 2026-12-11 | TAQ-10 PR 2: previous-leaf rollback slot | D-129 | #155 |
| 2026-12-11 | TAQ-10 PR 1: grep for nginx upstream allowlist | D-128 | #153 |
| 2026-12-11 | TAQ-67, TAQ-69: SUPPORT.md, public cert path, licence model | D-125..D-127 | #151 |
| 2026-12-11 | TAQ-7: CI smoke for real SMTP + WhatsApp delivery | D-123 | #148 |
| 2026-12-10 | TAQ-37 Part 2 PR 7: compose binds /srv/garda-agent into the API | D-120 | #146 |
| 2026-12-10 | Tablet: Night Desk redesign of lock/PIN, home and patrol running | D-121, D-122 | #145 |
| 2026-12-10 | TAQ-37 Part 2 PR 5: system update panel + SSE | D-119 | #144 |
| 2026-12-09 | TAQ-37 Part 2 PR 4: /system/update API with platform-admin+OTP | D-118 | #142 |
| 2026-12-09 | TAQ-37 Part 2 PR 2: cosign keyless sign + verify | D-115 | #138 |
| 2026-12-09 | TAQ-37 Part 2 PR 3: GHCR private-image token flow (resolves TAQ-70) | D-117 | #139 |
| 2026-12-09 | TAQ-37 Part 2 PR 6: migration up->down->up gate + header enforcement | D-116 | #136 |
| 2026-12-09 | TAQ-25 PR 7: enable-rollout rehearsal procedure | - | #131 |
| 2026-12-09 | TAQ-37 Part 2 PR 1: skeleton binary + systemd + installer step | D-114 | #135 |
| 2026-12-09 | TAQ-25 PR 6: client companies screens and realm-list leak fix | D-113 | #134 |
| 2026-12-09 | TAQ-37: /health reports real APP_VERSION | D-112 | #133 |
| 2026-12-09 | TAQ-66: never refuse SOS for a guard deactivated while on shift | D-110 | #127 |
| 2026-12-08 | TAQ-35: one-command installer for Ubuntu | D-096 | #107 |
| 2026-12-08 | Open the first SOS that arrives on a quiet page | D-106 | #126 |
| 2026-12-16 | TAQ-42 Lane B PR 3: ratify shipped Graphite palette | D-106 | #184 |
| 2026-12-08 | TAQ-42 Lane B PR 1: Graphite accepted, supersedes paper/ink | D-106 | #183 |
| 2026-12-08 | Replace AGPL mc in the off-site backup image with rclone | D-107 | #120 |
| 2026-12-08 | Proprietary licence, all rights reserved (draft for legal review) | D-105 | #118 |
| 2026-12-08 | TAQ-37: operator system status, restore drill and update/restore design | D-099 | #110 |
| 2026-12-08 | TAQ-25 design PR 3: enforce client companies' access | D-098 | #109 |
| 2026-12-08 | TAQ-25 design PR 2: client companies and grouping of sites | D-097 | #108 |
| 2026-12-08 | Design PR 1: one access Scope for web callers, route-matrix test | D-094 | #105 |
| 2026-12-08 | Design PR 0: incident photo kind, no audit log for site-limited users | D-092 | #102 |
| 2026-12-08 | Upgrade the web toolchain to Node 24 LTS | D-091 | #103 |
| 2026-12-08 | TAQ-25 design PR 4 (vendor staff across realms) and PR 5 (client logins) | D-104, D-108, D-109 | #117 #119 |
| 2026-12-08 | TAQ-38: managed-hosting decision options | - | #114 |
| 2026-12-08 | TAQ-30: cross-site guard rostering (migrations 019, 020) | D-102, D-103 | #113 #115 #116 |
| 2026-12-08 | TAQ-36: guided onboarding wizard | D-101 | #111 |
| 2026-12-08 | TAQ-28: per-client SLA and compliance scorecard | D-100 | #112 |
| 2026-12-07 | TAQ-63: setup and report screens follow dark mode | D-090 | #100 |
| 2026-12-07 | TAQ-64: unpinned new-key warning in the proof pack and the web | D-089 | #99 |
| 2026-12-07 | TAQ-60: per-record chain hash and check state in the Evidence block | D-086 | #96 |
| 2026-12-02 | TAQ-43..49, TAQ-54, TAQ-55, TAQ-59: UI revamp web | D-081, D-082 | #61 #77 #79 #83-#86 #88-#91 |
| 2026-12-02 | TAQ-51..53: UI revamp mobile | D-083..D-085 | #78 #92 #93 |
| 2026-12-02 | TAQ-57: signer and chain follow-ups (PR A, PR B) | - | #80 #87 |
| 2026-11-27 | TAQ-23: tamper-evidence explainer, claims table and demo | - | #69 |
| 2026-11-27 | TAQ-20: signed monthly proof-pack PDF | D-074 | #68 |
| 2026-11-26 | TAQ-17: per-site hash chain over attendance, scan and incident records | D-069 | #63 |
| 2026-11-26 | TAQ-19: time-bound checkpoint QR with signed window | D-072 | #64 |
| 2026-11-23 | TAQ-41: platform-admin-only user no longer gets 403 on GET /sites | D-068 | #62 |
| 2026-11-23 | TAQ-13: load test 2 sites / 10 guards | - | #60 |
| 2026-11-21 | Audit 2026-11-21 fixes | - | 67fd08a |
| 2026-11-22 | Mobile outbox: priority-0 items (SOS, SOS ack) independent | - | b7f4f69 |
| 2026-11-22 | Mobile: an SOS the tablet could not store is not shown as delivered | - | d94572b |
| 2026-11-22 | Tablet SOS ack without a verified PIN is only noted (migration 010) | D-065, D-066 | ecb92f6 |
| 2026-11-21 | SOS delivery gives up atomically with its ops alert | D-064 | 1dc07a4 |
| 2026-11-21 | Project skills for agents: verify, sos-delivery | D-063 | 12f2784 |
| 2026-11-18 | Promote page-local UI kits to components/ui (issue #41) | - | f63adb1 |
| 2026-11-18 | Device dialog reset to pending (issue #42) | - | f03356b |
| 2026-11-18 | Attendance chip total count, Table row-click (issues #43, #44) | - | 3cf9c62 |
| 2026-11-18 | WebSocket live patrol updates (issue #38) | D-062 | 9641f56 |
| 2026-11-17 | Site deactivation / soft delete (issue #34, migration 009) | D-060 | #35 |
| 2026-10-20 | Checkpoint GPS learned from scans | D-059 | 7e4a665 |
| 2026-10-07 | Initial scaffold, infra compose split, backend handlers | - | 60b3c05..d189988 |
| 2026-10-07 | PRD v3 decisions OQ-7/8/9, CLAUDE.md, PROGRESS.md, DECISIONS.md | - | 928fb4a |
| 2026-10-07 | Backend v1 core: multi-realm JWT + RBAC, device/guard auth | - | ace9df5 |
| 2026-10-07 | Infra: Alpine API image with pg_dump, compose fixes | - | ace9df5 |
| 2026-10-07 | Web v1: runtime config.js, multi-realm org picker, role-aware nav | - | 7d851f8 |
| 2026-10-07 | Backend: guard_name on list rows, GET /media/url | - | 8cfc11a |
| 2026-10-08 | CI/CD fixes: gosec pinned, web Docker image job, mobile CI manual-only | - | c3ffc59 |
| 2026-10-09 | Web UX overhaul: design system and web/DESIGN.md | D-022, D-023 | edf51a4 |
| 2026-10-07 | Docs: docs/api.md, the runbook (docs/ops/ since TAQ-117) | - | ace9df5 |
| 2026-10-12 | Mobile tablet app v1 | D-024 | 6cf55ba |
| 2026-10-12 | Hardening wave 1: backend reliability | D-026..D-030 | 5c8e2f5 |
| 2026-10-12 | Hardening wave 1: backend security | D-031..D-033 | e2314d6 |
| 2026-10-12 | Hardening wave 1: infra/ops/CI | D-034 | e906804 |
| 2026-10-12 | Wave 2 backend: guard sessions, signed checkpoint QR, patrol schedules | D-036..D-038 | 3a251e0 |
| 2026-10-12 | Wave 2 mobile: hardening MOB-2..MOB-11 | D-039 | d916d4f |
| 2026-10-12 | Wave 2 web: WEB-1..10 | D-040 | 9feb63b |
| 2026-10-12 | Wave 2 backend: users and device accounts via Keycloak admin API | D-041..D-049 | ab4c3aa |
| 2026-10-13 | Wave 3 web: users and access | - | f5811b7 |
| 2026-10-13 | Wave 3 web: floor plans, live patrol on the plan | - | 93087e3 |
| 2026-10-13 | Monthly recap per guard-day (F13) | D-051 | 7ac120f |
| 2026-10-13 | Keycloak 24.0.5 -> 26.8.0 | D-052 | 79255a3 |
| 2026-10-14 | Rebrand SecurePatrol -> GARDA | D-053 | ea706a6 |
| 2026-10-14 | Push notifications: Web Push (VAPID) + FCM | D-054..D-057 | 60141be, ea33a13 |
| 2026-10-14 | Dependabot clean-up, grouped monthly updates | - | c75c728 |
| 2026-10-14 | CI green on all workflows | - | 7bbc6bb, 6e617ba |
| 2026-10-16 | Flutter 3.47.7 + AGP 9 / Gradle 9.1 / Kotlin 2.2 | D-058 | 451d6a8 |
| 2026-11-27 | TAQ-58: verification usability (sign on export, amended records, export audit) | D-075 | #70 |
| 2026-12-07 | TAQ-62: warn about an unpinned new signing key | D-087 | #98 |
| 2026-11-26 | TAQ-56: signer service + signed_heads (signed chain heads) | D-071 | #66 |
| 2026-11-26 | TAQ-18: chain verification endpoint, export bundle and offline garda-verify | D-073 | #67 |
| 2026-12-07 | TAQ-61: compact SOS banner at 360 px | - | #97 |
| 2026-12-08 | TAQ-40: upgrade to React 19 | D-093 | #104 |
| 2026-12-08 | TAQ-40: upgrade to Vite 8 | D-095 | #106 |
