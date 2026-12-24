---
status: Accepted
date: 2026-12-24
supersedes: []
superseded_by: []
amends: [D-200]
amended_by: []
---
# D-203 - One FieldActor for the tablet and the guard phone
- **Status.** Accepted (2026-12-24, TAQ-164). Does the `FieldActor` follow-up D-200 left open. Internal only: no
  change to auth, revoke rules, the 7-day grace, audit action names, rate limits, error codes or the API.
- **Context.** TAQ-158 (#293) admitted the guard phone next to the tablet with its own checks: a `phone` request local
  beside `device`, `GetPhone`/`SetPhone`/`FieldSource`, a phone branch in `requireGuard`, `resolveGuard` and
  `RequireDeviceOrPhone` before each fell back to `CheckActiveDevice`, and `GetPhone(c) != nil` tests in handlers.
- **Decision.**
  - **One value.** `middleware.FieldActor{Device, Phone}` (exactly one set) is the calling tablet or guard phone, in
    the request local `field_actor`. `LoadDevice` sets it for a registered tablet in any status, `phoneAuth` for a
    paired phone. `GetFieldActor` returns it, or nil for web users and unregistered tablets. `GetDevice` stays as a
    reader of the tablet half for tablet-only code (push token, telemetry, `/device/me`, `HideSignedQR`).
  - **One admission check.** `checkActor(c, phone)` decides for every field route: no actor → 403
    `device_unregistered`; a phone → admitted only where the route allows phones, else 403 `phone_not_allowed`; a
    tablet that is not active or has no site → 403 `device_<status>`. `CheckActiveDevice`, `RequireActiveDevice`,
    `RequireDeviceOrPhone` and every `Require*Guard` and `RequireRolesOrGuard` (through `resolveGuard`) call it.
  - **Handlers ask the actor, not the kind of client.** `Source()` (ID and site: guard-token binding, rate-limit keys,
    `siteFor`, `deviceSite`), `OwnGuard()` (the only guard a phone may act for: `X-Guard-ID` override, the PIN gate,
    the roster filter; "" for a tablet), `IsPhone()` (media kind limit, no web access scope) and `RevokedPhone()` (the
    grace checks `phoneGrace` and `phoneGracePhoto`). `GetPhone`, `SetPhone` and `FieldSource` are deleted.
  - **Narrower than D-196's sketch.** The acting guard and its proof stay in `GetGuard` and `GetGuardAuth`; folding
    them into the actor (D-196 "Field actor", `Guard`, `Proof`, `Via`) would touch every field handler for no
    behaviour gain. D-201 is unaffected: queued records keep the guard token they were made with.
- **Tests.** `internal/middleware/device_test.go`: `checkActor` for no actor, active, revoked and siteless tablets,
  and active and revoked phones on tablet-only and phone routes; what each actor answers. Integration
  `TestFieldActorMatrix`: one patrol route as an active tablet (201), a revoked tablet (403 `device_revoked`), an
  active phone (201, tablet-only route 403 `phone_not_allowed`), a revoked phone with a record before `revoked_at`
  (201, `device_revoked_later`), after it (401 `phone_revoked`) and older than 7 days (400 `timestamp_out_of_range`),
  plus `pair_issue`, `pair_redeem`, `pair_approve`, `pair_reject` and `pair_revoke` rows for the phone and the tablet.
