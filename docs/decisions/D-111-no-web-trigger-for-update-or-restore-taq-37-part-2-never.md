---
status: Superseded
date: 2026-12-09
supersedes: []
superseded_by: [D-112]
amends: []
amended_by: []
---
# D-111 - No web trigger for update or restore (TAQ-37 part 2; never merged, superseded by D-112)
- **Status.** superseded by D-112. Written 2026-12-09 in PR #130, which was closed unmerged; entry backfilled
  2026-12-19 (TAQ-114) so the citations in D-112 resolve. A second draft also numbered D-111 (TAQ-25 client company
  screens) landed as D-113.
- **What it proposed.** With no owner answer on TAQ-37 part 2, adopt the recommendations of
  [docs/design-taq-37-update-restore.md](../design-taq-37-update-restore.md): A = 0, the status page only and no web
  trigger for updates (D-099); B = no restore button; C = public release images, so a host needs no long-lived registry
  token; D = the status page keeps asking `api.github.com` for the newest tag.
- **Why it did not ship.** The owner answered A = 2 (host agent), B = No, C = Private and D = Yes; D-112 records those
  answers and the host-agent design is [docs/design-taq-37-host-agent.md](../design-taq-37-host-agent.md).
