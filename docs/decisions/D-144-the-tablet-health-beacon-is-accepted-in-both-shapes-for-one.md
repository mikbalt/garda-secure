---
status: Accepted
date: 2026-12-19
supersedes: []
superseded_by: []
amends: [D-049]
amended_by: [D-162]
---
# D-144 - The tablet health beacon is accepted in both shapes for one release (observability PR 1)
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
