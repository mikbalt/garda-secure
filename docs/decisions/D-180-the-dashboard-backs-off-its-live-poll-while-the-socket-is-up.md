---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-180 - The dashboard backs off its live patrol poll while the socket is up
- **Status.** accepted (2026-12-22, TAQ-138). No API change.
- **Context.** D-174 made the Patrol page poll `['patrol-live']` at 60 s while the patrol WebSocket is up, but left
  the dashboard on a fixed 10 s poll of the same entry, with no socket of its own.
- **Decision.** The dashboard opens the patrol socket with `usePatrolLive` (only when the user may view patrols)
  and polls at `LIVE_POLL_CONNECTED_MS` while it is up and `LIVE_POLL_FALLBACK_MS` while it is down, as the Patrol
  page does. Its overdue-checkpoint actions now follow the pushed nudges.
- **Test.** `web/src/pages/Dashboard.test.tsx` counts `/patrol/live` calls with the socket down and up.
