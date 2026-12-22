---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-182 - One push refresh table; alert before refresh; isolated refreshes
- **Status.** accepted (2026-12-22, TAQ-98). Mobile only, no API change.
- **Context.** The tablet's push code mapped a message `type` to what it reloads in four switches (parsing, the
  background handler, the foreground `handle()`, the resume path) that had to agree.
- **Decision.** `PushKind` carries its wire `type` and the `PushRefresh` it triggers; `PushService._refresh` is
  the only place that calls the `DeviceSession` reloads and runs them in a fixed order (device, sync, sos, status).
  Three behaviour changes: a new alert (SOS, patrol not started) shows before the refresh, so the alarm never
  waits on the network; one failing refresh no longer skips the others, on resume too; an unknown `type` parses
  to `PushKind.unknown` and is dropped, kept apart from known types that reload nothing. An `sos_ack` still cancels
  only after the refresh confirms it (D-166). The flag store keeps refreshes and sos acks apart; the
  `push_pending` file format is unchanged. `push_service.dart` is split into `push_message.dart`,
  `push_platform.dart` and `push_service.dart`, which re-exports the other two.
- **Test.** `mobile/test/push_service_test.dart`: the kind table round-trips, foreground and resume reload the
  same API paths, the flag file round-trips, and the D-166 ack cases.
