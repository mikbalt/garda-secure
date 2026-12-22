---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-166 - A tablet cancels an SOS alarm only after the server confirms the acknowledgement
- **Status.** accepted (2026-12-22).
- **Context.** TAQ-122. The FCM `sos_ack` data message is `{type, site_id, ref_id, title, body}`: it carries no token
  or signature. The tablet never marked an SOS acknowledged from it (the SOS list always comes from
  `GET /device/sos`), but both the foreground handler and the background isolate cancelled the local SOS notification
  for `ref_id` without checking anything. A forged, stale or mis-addressed `sos_ack` could silence a ringing SOS alarm.
- **Decision.** The push is a hint, not proof. Foreground: on `sos_ack` the app re-reads `GET /device/sos` and cancels
  the alarm only if the refresh succeeded and `ref_id` is no longer listed (the list holds only unacknowledged alerts,
  verified or not, D-065). Background: the isolate does not cancel; it leaves a `sos_ack:<ref_id>` refresh flag and the
  app applies the same check on resume. An ack it could not check (server unreachable) stays in the flag store for the
  next resume. A dropped ack is logged with the SOS id only. No payload, server or crypto change; a signed ack token
  was considered and not taken (it needs a key and a design for one alarm-silencing path).
- **Consequences.** After a genuine acknowledgement the alarm keeps ringing on a tablet whose app is in the background
  until the app comes to the foreground and refreshes (or the guard dismisses it). Callers of `DeviceSession.refreshSos`
  get a `bool` (true when the list was re-read).
