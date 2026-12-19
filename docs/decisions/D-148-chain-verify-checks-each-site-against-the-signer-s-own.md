---
status: Accepted
date: 2026-12-19
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-148 - chain_verify checks each site against the signer's own record (TAQ-118)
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
