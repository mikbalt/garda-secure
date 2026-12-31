---
status: Accepted
date: 2026-12-24
supersedes: []
superseded_by: []
amends: [D-194, D-199]
amended_by: []
---
# D-202 - A revoked tablet pairs again by QR; pairing steps have named audit actions
- **Status.** Accepted (2026-12-24, TAQ-162 cleanup). Does the two follow-ups D-199 left open.
- **Context.** After D-195 a tablet gets in only by pairing, but `PUT /devices/:id` still turned a revoked tablet back
  to `active` ("Re-activate" on the web), which breaks RevokedStaysRevoked: the Keycloak user stays disabled, so the
  row came back without a working credential. Pairing steps were audited as `METHOD route`, except the scan
  (`pair_scanned`), so the audit view could not name them.
- **Decision.**
  - **No re-activation.** `PUT /devices/:id` with `status: active` on a revoked tablet answers 409 `device_revoked`.
    The web drops the "Re-activate" button and modal mode; the revoked list tells the admin to pair the tablet
    again. The same tablet pairs again by QR like any other: a new devices row and a new Keycloak user (the pair flow
    needed no change, `TestRevokedTabletPairsAgainByQR`). The revoked row stays as history.
  - **Named audit actions.** `middleware.SetAuditAction` replaces the row's `METHOD route` action. Pairing writes
    `pair_issue` (`POST /pair-tokens`), `pair_redeem` (the first scan on `POST /pair/redeem`, was `pair_scanned`),
    `pair_approve` (Setujui), `pair_reject` (Tolak, `/deny`) and `pair_revoke` (a tablet set to `revoked`, and
    `DELETE /guard-phones/:id`). The rows of failed attempts carry the same name with their status code. Closing an
    unscanned QR (`DELETE /pair-tokens/:id`) and polls keep the generic action. This replaces the names D-194 sketched
    (`pair_issued`, `pair_scanned`, ...).
  - **Old rows stay.** `audit_log.action` is free text (no enum or check), so no migration. Existing `pair_scanned`
    and `METHOD route` rows are left as they are: pre-production, and audit rows are a record that is not rewritten.
- **Consequences.** A tablet that comes back after a revoke shows up twice in the list (revoked and active), under
  the label it sent. A guard's phone already could not come back (`rekeyPhone`), so nothing changes there.
