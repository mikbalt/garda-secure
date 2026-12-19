---
status: Accepted
date: 2026-12-07
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-089 - The unpinned new-key warning in the proof pack and the web (TAQ-64)
- Status: accepted 2026-12-07. Closes the "not done" of D-087. No migration; statuses, verify results and exit codes unchanged.
- The pack prints the D-087 warning (EN/ID) on its first page, from the same `Verify` run that gives its status. The server passes no pins
  (`CHAIN_KEY_PINS` is not the client's pin), so every pack made after a new epoch warns, also for a reader who pinned the key.
- The download sends `X-Proofpack-Unpinned-Keys`; a kept copy stores it as object metadata. The list is cut at 5 ids of 80 characters.
- No web page shows the online check, so the web notice is on Reports -> Proof pack, after a download.
- A copy kept before this change has no warning, and a final copy is never rewritten.
