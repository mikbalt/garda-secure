---
status: Accepted
date: 2026-12-16
supersedes: []
superseded_by: []
amends: [D-074]
amended_by: []
---
# D-143 - Client users download the proof pack, with a plain status banner and without flag totals (TAQ-27)
- **Status.** accepted. The owner decided that clients may download packs that are not final or whose chain check failed.
- **Decision.** `GET /sites/:id/proof-pack` is open to `client-readonly` beside `admin` and `supervisor`; `hr` stays out. A
  client's PDF starts with a banner, and the web shows the same one after the download. Red when the status is `failed`: "This
  pack's integrity chain did not verify. Contact your provider." Amber when the month is not over or the status is
  `unsigned_tail` or `not_proven`: "This proof pack covers a period that is not yet final. Figures may change." No banner for
  `signed`, or for `no_activity` in a past month. These packs are allowed because a refusal would hide the problem from the
  party the proof is for; the banner tells them instead. The client's PDF leaves out the warning-flag totals, as D-141 does
  everywhere else. The kept copy (`stored=true`) is a staff PDF with those totals, so it is 403 for a client user.
- **Alternatives.** Signed packs only: rejected by the owner. The same PDF for both sides, flag totals included: rejected, it
  shows clients what D-141 hides; the figures are not signed, so leaving them out does not change what can be checked. A
  client edition of the kept copy: rejected until a client asks, a pack can be made again for any month.
- **Consequences.** A client's download asks the signer for a fresh head, as a staff download does. It writes no chain entry,
  and it is recorded in `export_audit`. Staff packs do not change. The bundle that `garda-verify` needs still comes from staff.
  Amends D-074 (who, and the flag totals).
- **References.** `handler/proofpack.go`, `Compose` in `proofpack/layout.go`, `ProofPackReport.tsx`. Links D-074, D-075, D-108, D-141.
