---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-185 - The home "Perlu tindakan" card shows an open SOS
- **Status.** accepted (2026-12-22, TAQ-148). No API change.
- **Context.** The card on Today built its items from overdue checkpoints, missed patrols, absences, attendance
  review, high incidents and pending tablets, but not SOS. With no other item it said "Semua aman" directly under
  the red SOS banner.
- **Decision.** While any SOS is unacknowledged the card's first item is `SOS aktif: <lokasi> — <N> menit yang lalu`
  for the newest open SOS (by `fired_at`), with `+N SOS lainnya` when there are more. It reads the same realm-wide
  `GET /sos/active` query and 10 s poll as the banner (`useActiveSos`), so both always agree; the location is the
  site name. The button opens the SOS tab of that site. "Semua aman" shows only when the card has no item at all.
- **Test.** `web/src/pages/Dashboard.test.tsx` renders Today with open SOS and with none.
