---
status: Accepted
date: 2026-12-02
supersedes: []
superseded_by: []
amends: []
amended_by: [D-086]
---
# D-078 - Web: Evidence block in record detail (TAQ-48)
- **Date:** 2026-12-02 · **Status:** Accepted.
- `components/ui/Evidence` shows a record's reference (mono, with copy), time, device, GPS and plausibility flags inline, open by default, in the incident, patrol session and attendance (history) drawers. `FlagBadges` stay in table rows.
- The API has no per-record hash or verified state yet (hashes live in the chain, D-073), so the block shows the record ID and draws the "Verified" seal only when a caller passes `verified`. No drawer does today; wire it when the API exposes a per-record proof, never from the client.
