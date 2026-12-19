---
status: Accepted
date: 2026-12-19
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-153 - The tablet sends the documented health beacon (TAQ-94 PR 5)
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
