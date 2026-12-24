---
status: Accepted
date: 2026-12-23
supersedes: []
superseded_by: []
amends: []
amended_by: [D-201, D-203]
---
# D-200 - Guard phone QR pairing as built: guard-scoped pair token, phone session cookie, PIN gate, patrol and SOS only
- **Status.** Accepted (2026-12-23, TAQ-158). Records how D-194 and D-196 were built for the guard's own phone, on
  the pair-token core of D-199. Scope is the owner's v1 answer: Setujui within 5 minutes, PIN gate at open, patrol and
  SOS only, a new pairing replaces the guard's old phone.
- **Context.** D-199 built the shared core for tablets only (scope `site`). TAQ-158 adds the guard scope and the
  phone (PWA) without forking the core.
- **Decision.**
  - **Schema (migration 032).** `pair_tokens` takes scope `guard`, `guard_id` (CHECK: set exactly for `guard`) and
    `guard_phone_id`, plus the D-194 CHECKs that tie `device_id` to `site` and `guard_phone_id` to `guard` and to
    Setujui. `guard_phones` is D-196's table as designed, with the partial unique index `guard_phones_one_active`.
    The daily retention keeps a token that a `guard_phones` row was paired by (`paired_via` is a NOT NULL foreign
    key, so deleting it would fail).
  - **Core (`internal/pairing`).** `GuardScope` joins `SiteScope` in the sealed `Scope`; `Issue` takes either.
    `Redeem` takes a `ClientKind` (`tablet` scans `site`, `phone` scans `guard`): the scan `UPDATE` matches the
    client's scope, so a wrong-kind client never binds the token and gets 409 `pair_wrong_device`, the code stays
    usable. Collecting a guard token runs `collectPhone` in the redeem transaction: the first time it revokes the
    guard's active phone (`replaced`) and inserts the new row; after a lost answer it gives the same row a new
    secret (the old cookie stops working), and if the phone was revoked since it answers `pair_code_used`. The
    secret is 256 bits from `crypto/rand`, base64url (43 characters), wrapped in `secret.Value`; only its SHA-256 is
    stored. Windows are unchanged (scan 10 min, Setujui 5 min, collect 10 min).
  - **Issue.** `POST /pair-tokens {scope:"guard", site_id, guard_id}` (admin, supervisor): `guard_id_required`
    when missing; a guard who is not active or does not work at the site answers 404 like an unknown one.
  - **Phone authentication.** A request without `Authorization` that carries `__Host-garda_phone` is checked as a
    phone: `X-Garda-Client: phone` is required on every request (not only writes), the cookie must be 43 base64url
    characters before any lookup, the session must be unrevoked and unexpired (30 days idle, moved forward and the
    cookie re-sent at most once a day). A revoked phone gets 401 `phone_revoked` with `reason`. The principal is
    `phone:<id>` with no roles and no realm scope, so every `RequireRoles` route refuses it.
  - **Scope enforcement.** `CheckActiveDevice` answers a phone 403 `phone_not_allowed`, so every field route refuses
    it by default. Exactly these admit it: `GET /device/routes`, `POST /device/guard-sessions`, the three patrol
    session routes (`RequirePatrolGuard`) and `POST /sos` (`RequireSOSGuard`). The phone always acts for its own
    guard (the `X-Guard-ID` header is ignored), and guard rules (active, works at the site; SOS for a deactivated
    guard on shift) are the tablet's. `FieldSource` gives handlers the calling tablet or phone and its site; phone
    records have `device_id` NULL. The guard token binds the phone ID where a tablet's binds the device ID.
  - **PIN gate.** `POST /device/guard-sessions` accepts a phone for its own guard only (another guard: 403
    `guard_not_allowed`), with D-036's lockout. The PWA asks for the PIN at every launch and after 15 minutes in the
    background, keeps the guard token in memory only, and offers SOS on the PIN screen.
  - **Web, issuer side.** "Pasang HP satpam" (since the revoke change: "HP satpam", see below) (capability `pairGuardPhone`: admin, supervisor) on each active guard
    in Satpam opens the tablet pairing modal with the guard: QR, countdowns, device label, Setujui / Tolak. A guard
    without a PIN gets a warning and Setujui stays disabled.
  - **Web, phone side (`jaga.html`).** A second Vite entry, served by the web container for `/pair/*` and `/jaga/*`
    (no access log on `/pair/`, no-store HTML) with its own manifest (`/jaga/manifest.webmanifest`, scope `/jaga/`).
    `/pair/<code>` validates the code, shows "Pasang HP ini untuk patroli" and POSTs only on the button press, then
    polls every 2 s ("menunggu Setujui"); 429, 5xx and network errors keep waiting. `/jaga/` is the PIN gate, the
    routes, start, scan (BarcodeDetector), finish and SOS, plus the revoked screen ("dilepas oleh supervisor" or
    "diganti oleh HP baru"). It calls the API through `api/resources/phone.ts` (fetch, same-origin cookie) and loads
    no keycloak-js: pairing error texts moved to `i18n/errors.pair.ts`, shared with the dashboard. The page's
    Permissions-Policy allows `camera=(self)` (one SPA header file; the browser still asks the user).
  - **Not built in this change (D-196 parts beyond the v1 scope above; follow-ups).** Offline-first (IndexedDB cache
    and outbox, Background Sync, backoff, photo compression) and the offline PIN check, so `/device/roster`,
    `/device/shifts` and `/device/status` stay closed to the phone; the service worker and install prompt; the WASM
    QR fallback; the damaged-QR photo (`/media`); the `FieldActor` refactor (`FieldSource` covers what these routes
    need).
  - **Revoke (D-196, added to the same PR).** Deactivating a guard (`PUT /guards/:id`, D-170) revokes their phone
    with `guard_deactivated` inside `updateGuard`'s transaction, next to the roster close. `GET /guards/:id/phones`
    and `DELETE /guard-phones/:id` (admin, supervisor; realm and site checked like other guard routes; the revoke is
    audited and idempotent) back "HP satpam" in Satpam: the button now opens the guard's phone list (label, paired,
    last used, Aktif / Dilepas / Diganti / Satpam dinonaktifkan), "Lepas HP" with a confirm, and "Pasang HP baru",
    which opens the pairing modal. Revoked mid-shift: `phoneAuth` lets a revoked phone through only for POST
    `/sos`, `/patrol/sessions`, `.../scans` and `.../end`; those handlers accept the record when its event time is
    before `revoked_at` (the D-006 window still applies) and add the flag `device_revoked_later`, and answer 401
    `phone_revoked` otherwise. SOS is always accepted and flagged: a guard in danger is never refused.
- **Tests.** `internal/integration/phone_pairing_test.go`, one rule each: NoCredentialWithoutApproval (no
  `guard_phones` row or cookie before Setujui), OneDeviceGetsTheCredential and replay (a second install before and
  after Setujui, a collect after the window), NeverScannedLate, NeverApprovedLate, Tolak stays dead,
  OneActivePhonePerGuard (pair A, pair B, A gets 401 `phone_revoked` `replaced`; the index refuses two active rows),
  RevokedStaysRevoked for a re-collected secret, wrong guard (other site, malformed, other realm, `X-Guard-ID` and
  another guard's PIN), wrong device both ways, the CSRF header, 30-day expiry, and the scope list (patrol and SOS
  pass; clock-in, clock-out, shifts, roster, status, incidents, media and staff routes refuse). Revoke:
  `TestGuardDeactivationRevokesPhone` (deactivate, then the phone gets 401 `guard_deactivated`),
  `TestSupervisorRevokesPhone` (list, other realm 404, hr 403, revoke 204 twice, then 401 `supervisor`) and
  `TestRevokedPhoneGrace` (start and scan before `revoked_at` accepted with `device_revoked_later`; a later scan, a
  scan with no time, a new patrol, routes and the PIN gate refused; SOS accepted and flagged).
