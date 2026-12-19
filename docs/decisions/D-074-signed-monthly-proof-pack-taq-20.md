---
status: Accepted
date: 2026-11-27
supersedes: []
superseded_by: []
amends: []
amended_by: [D-141, D-143]
---
# D-074 - Signed monthly proof pack (TAQ-20)
- **What.** `GET /sites/:id/proof-pack?month=&lang=` returns a PDF (`internal/proofpack`, built with the existing `export.Doc`
  on go-pdf/fpdf: no new dependency, no migration). It holds the month's attendance (guard-days and shifts), patrols,
  incident counts by severity and warning-flag counts (TAQ-21), per day and per guard (names and counts only: no employee
  id, photo, GPS or incident text), the chain section (entries in the month, the chain head, the newest signed head with
  seq, signed_at, key_id, signature, and the key fingerprint to pin) and, on its own last page, the steps to check it with
  `garda-verify` and the "What VALID does NOT prove" list. English and Indonesian ("Satpam"); default is the site language.
- **Same engine, no second opinion.** The chain section comes from `chainproof.Export` and `chainproof.Verify` (the code
  behind the export and `garda-verify`), run for the month with `--expect-from/--expect-to` as the instructions tell the
  reader. The pack never signs, hashes or judges the chain itself. The command printed on the last page is the one that
  gives the result the pack states.
- **Honest status.** `signed` only when `Verify` says VALID, i.e. a signature made after the month ended covers the last
  entry. No signed head, entries after the newest one, or a newest head older than the end of the month is **UNSIGNED
  TAIL**, in a banner on the first page and again on the last; a broken chain is **CHAIN CHECK FAILED**; a month without
  chain entries is **NO ACTIVITY** (a pack, not an error, and not a proof that nothing happened). The "passed" wording says
  the server checked itself and points to the client's own check. The current month can be generated; it says it is not over.
- **Who.** `admin` and `supervisor` (the export's roles; the pack names guards and counts, the bundle behind it holds
  record text). Another realm's site is 404. It uses the chain export's slots, per-user limit and size limits.
- **Schedule.** Job `proof_packs` (every 10 minutes, same window as the monthly recap: from 07:00 site time on day 1 to day 5)
  keeps the previous month's pack in the backups bucket. Rules: `proof-packs/<site>/<month>.pdf` (final) is written once, only
  when the pack's status is `signed`, and a month that has it is skipped. Until then the latest pack is kept as
  `<month>.open.pdf` whatever its status (`unsigned_tail`, `failed`, `not_proven`, `no_activity`); the status is stored as object
  metadata (`Proofpack-Status`) and served as `X-Proofpack-Status`, so an open copy can never be mistaken for a signed one. The
  open copy is written at the first run and replaced by the latest pack in the first ten minutes of each hour (the signer signs
  hourly), never after the final copy exists. A month too large to check here (or timing out) still gets a pack, `not_proven`,
  saying the chain was not checked. Existence checks and a conditional write make a rerun, a second worker or a crash harmless.
  `?stored=true` reads the kept copy (final first), with the same per-user limit and slots as the other chain reads.
  A month nobody generated before the window closed has no kept copy: generate it from the web.
- **Figures are not signed (review of PR #68).** The attendance, patrol, incident and flag figures are read from the database
  when the pack is made; `garda-verify` does not check them and no signature covers them. The PDF says so directly under the
  summary heading ("as of <time>; not signed"), in the signed banner ("record chain only") and as a "does NOT prove" bullet.
  Records changed again after the month are counted in the chain section, and `unverified_records` has its own banner.
  The chain and the figures are read in one snapshot inside the export's slot and statement timeout. Guards whose only record
  is an incident get a row, so the table adds up to the total.
- **Known, later.** Empty detail in "CHAIN CHECK FAILED. ." when the verifier gives no reason; `time.Now` vs `service.Now`;
  a stored copy is always in the site language whatever `lang` is asked; the flagged-scan count (session start) and the flag
  table (event time) use different time bases; the hourly retry gate is `now.Minute() < 10`; an empty month is retried hourly
  for five days; a signer outage of about four days or more leaves only an open copy and no alert.
- **Web.** Reports → Proof pack (admin, supervisor): month, language, download the pack, the kept copy, and the export bundle
  its last page asks for (`GET /sites/:id/chain/export`, unchanged).
- **Limits kept.** The pack is made from the database as it is now; garda-verify on a fresh export is still the check that
  does not trust the server. Pinning needs the fingerprint from installation: the one printed in the pack is the server's
  claim, and the instructions say to compare it with the one the client holds.
- **Added (TAQ-57).** The endpoint answers 400 `verify_too_large` for a month that is too large (or too slow) to check, while only the scheduled job writes a pack with status `not_proven` for it. A kept copy that is not the final signed one downloads as `proof-pack-<site>-<month>-<lang>.open.pdf` and the web shows the status that came with the file.
