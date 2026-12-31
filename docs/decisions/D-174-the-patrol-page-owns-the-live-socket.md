---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-174 - The Patrol page owns the live socket, so its badge poll backs off too
- **Status.** accepted (2026-12-22, TAQ-131). No API change.
- **Context.** D-062 polls `['patrol-live']` every 60 s while the patrol WebSocket is up and every 10 s while it
  is down. The Patrol page also watched that cache entry for the overdue badge with a fixed 10 s interval, and
  TanStack Query refetches at the shortest interval of all observers, so the page polled every 10 s anyway.
- **Decision.** `Patrol.tsx` calls `usePatrolLive` once and polls at 60 s or 10 s from its `connected`; it passes
  `connected` to `LiveTab`, which no longer opens its own socket. The socket now stays open on the history and
  routes tabs too, so the badge follows the nudges there. The dashboard's own 10 s poll is unchanged.
- **Test.** `web/src/pages/Patrol.test.tsx` counts `/patrol/live` calls with the socket down and up.
