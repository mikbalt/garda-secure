---
status: Accepted
date: 2026-12-19
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-155 - Per-kind outbox rules live in an OutboxPolicy registered by the feature layer (TAQ-95)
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
