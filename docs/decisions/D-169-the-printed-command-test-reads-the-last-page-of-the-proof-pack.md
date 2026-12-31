---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-169 - The printed-command test reads the last page of the proof pack
- **Status.** accepted (2026-12-22).
- **Context.** `TestProofPackPrintedCommandRuns` read page 3 with `pdftotext -f 3 -l 3`. The page count follows the
  data (a long per-guard or per-day table adds pages), so a pack of four pages put the chain section on page 3 and
  the test found no command (TAQ-120).
- **Decision.** The test extracts the whole pack and takes the text after the last form feed, the page break
  pdftotext writes after every page. It still asserts that the command is on the last page. The test site now has
  60 extra guards so the pack runs past three pages on every machine.
- **Consequences.** Test-only change; the pack and `garda-verify` are unchanged.
