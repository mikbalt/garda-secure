---
status: Accepted
date: 2026-12-07
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-088 - SOS banner: latest arrival first, arrivals always in view (TAQ-61)
- Status: accepted 2026-12-07. Display only: no change to polling, sound, acknowledgement or the API.
- The compact banner shows 2 rows on a phone and 5 on desktop; the rest sit behind "+N".
- Rows are ordered by `received_at`, not `fired_at`: an SOS synced late from an offline tablet has an old time but is new to the control room.
- When more alerts arrive at once than the collapsed rows hold, the banner opens; an expanded list scrolls back to the top on any arrival.
  The first load stays collapsed. Every alert of a poll is announced to screen readers, not only the first.
