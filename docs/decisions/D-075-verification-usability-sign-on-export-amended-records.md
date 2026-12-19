---
status: Accepted
date: 2026-11-27
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-075 - Verification usability: sign on export, amended records, online states, export audit (TAQ-58)
- **Status.** Accepted 2026-11-27. Follows D-071 (signer), D-073 (verification), D-074 (proof pack). Migration 015. Does not change the
  verifier's rules, the exit codes or the signer's refusal rules.
- **Why.** Four things made the honest case look like the bad one: a bundle ending today was `UNSIGNED TAIL` (exit 7) until the next hourly
  head; a record amended after the bundle's end head gave exit 8, so `--allow-unverified-records` became habit; the online check showed
  `unsigned_tail`, `unverified_records` and `no_entries` as `valid:false`, like a broken chain; and exports, which hold personal data, left no trace.
- **Sign on export.** Before the snapshot (so the snapshot sees the new row), the bundle export, the proof-pack endpoint, the stored-pack
  job and the scheduled job call the signer's existing on-demand `POST /sign` (`signer.Client`, `SIGNER_URL`, internal network only, 8 s). The
  signer decides: its refusal rules (lower seq, other hash at a signed seq, broken links, lost heads) are untouched and a refusal is passed on, never
  retried or worked around. An unreachable, refusing or unconfigured signer never fails the export: the bundle is made, ends on whatever signed
  head exists, and says why in `manifest.json` (`signing`, `signing_reason`) and `X-Bundle-Signing`. The manifest is unsigned and only explains: the
  verifier still decides from the signatures (a manifest claiming "signed" cannot turn an unsigned tail into valid; tested). The online check never signs.
  *Rate limit:* a head obtained for a site is reused for 10 s (`signer.ReuseWindow`, per API process), so a burst of exports signs once; entries made in
  those seconds can still be an unsigned tail. An unchanged head is idempotent in the signer anyway.
- **Range ending today.** Unchanged and on purpose: `--expect-to` for a day that is not over cannot be authenticated, because no signature can vouch for entries made after it
  (exit 10). The honest flow is to export a day after it ended; the fresh head is then signed after the range ended. Accepting an open range would let an exporter cut a bundle at an old head
  and hide the hours after it, which is what the check exists to catch.
- **Amended records.** `chainproof.Export` finds the newest entry that supersedes an entry of the bundle; if it lies beyond the end, the end moves on to the first signed head at or
  after it (else the chain's end), repeating until nothing points past the end, bounded by the entry limit. The verifier is unchanged: `superseded` with a `next_seq` beyond the bundle is still
  exit 8 (a bundle cut back, or a label nothing proves; the attacker tests of D-073 stand, plus `TestForgedSupersededLabelStillExits8`). Cost: a record amended much later pulls the bundle
  to a later head; past the entry limit it stops extending and the records stay unverified instead of failing the export.
- **Online states.** The response gains `summary: {state, tone, message}`: `valid_pinned`, `unverified_trust`, `unsigned_tail` (also `unsigned` and `stale`), `unverified_records`, `no_entries`, `broken`
  (also `bundle_invalid`). `valid` is `true` only for a pinned pass, `false` only for `broken`, `null` for everything else (D-073 kept `null` for "not shown to the caller"; it now also
  means "not proven yet"). `status` stays the raw verifier status. No web page shows the check today; the contract is in `docs/api.md`.
- **Export audit.** Table `export_audit` (append-only by trigger like `audit_log`): realm, site, actor (user name, or `system:scheduler`), kind (`bundle`, `proof_pack`), range, bytes, result
  (`ok`, `too_large`, `failed`), signing outcome, short detail; no record content. Written for every bundle and proof pack, including the stored copy read and the scheduled keep, and for
  refused or failed ones. Fail closed: if the row cannot be written the file is not sent. `GET /sites/:id/chain/exports` (admin, supervisor, the site's realm; other realm 404, hr and
  client-readonly 403). Not tamper-proof against the database owner, and it does not follow the file after download.
- **Review changes (same PR).** (1) Requests turned away at the gate (`verify_busy`: slot or per-user rate limit) are not audited, on both the bundle and the proof-pack path: the table is append-only, so
  an unaudited loop of rejected calls would otherwise fill it for good; real attempts and real failures (too large, failed) are. (2) Real scale of the scheduler's rows: the open copy is refreshed in the first ten minutes of every hour
  while no signed copy exists, about 24 rows a day and 720 a month per site if each refresh were audited, with no retention. Decision: the job audits only the final kept copy (once per site and month) and its failures (at most one a day per
  site), as `kind scheduled`, actor `system`; the hourly refresh is not recorded. The list leaves `scheduled` rows out unless `kind=scheduled` or `include_system=true`, and takes `actor` and `kind` filters. Migration 015 was changed
  for this before it was merged (kind `scheduled`). (3) The signer's own refusal text no longer goes into the manifest, the verifier output or the audit: reasons are fixed codes (`signer_unreachable`, `signer_refused`, `signer_unconfigured`,
  `signer_error`); the raw text is in the server log only. (4) An unsigned tail after a reused head says so. (5) A failure of the signer is remembered for 5 s (all sites for an outage, the site for a refusal), so a dead signer holds an export slot
  for its timeout once, not on every export. (6) Tests of the amended record and the forged label also run with `--expect-from/--expect-to` and with an anchor, and the extension stopping at the entry limit is tested.
- **Known, later.** A site-limited admin (`sites` claim) reads the audit of the sites they may see only (via `siteFor`); a web page for the audit; Prometheus alert on `signing != signed` rates; the reuse window is per process, not shared between API replicas; 
