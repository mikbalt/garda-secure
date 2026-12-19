---
status: Accepted
date: 2026-12-19
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-151 - One typed verdict for chain verification (TAQ-72)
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
