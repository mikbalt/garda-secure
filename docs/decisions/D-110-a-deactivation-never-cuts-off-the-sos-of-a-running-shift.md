---
status: Accepted
date: 2026-12-09
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-110 - A deactivation never cuts off the SOS of a running shift (TAQ-66)
- **Date:** 2026-12-09 · **Status:** Accepted (PR #127, merged). The owner has not confirmed the 24 hour bound or the limits
  below. Migration 021. Supersedes "deactivating refuses everything" of the TAQ-30 design.
- A guard has one status for all sites, set by the home site's admin, who may not see a shift at another site or realm.
- `POST /sos` and `/attendance/clock-out` accept a deactivated guard on a shift at the tablet's site, now or at the time
  the request was queued. Sign-in, clock-in, selfie and every other record stay refused, as does everything off shift.
- On a shift: inside the clock window, without an earlier clock-out, of a shift that starts **no later than 24 hours
  after the deactivation**; or clocked in within the last 24 hours. The bound covers back-to-back, split and same-day
  shifts elsewhere, and keeps a dismissed guard from returning indefinitely. `guards.deactivated_at` (set by a trigger)
  holds that moment; guards already inactive at the upgrade get their last change time.
- Templates generate nothing for an inactive guard. Editing or deleting their template keeps the shifts inside the bound
  (detached from the template) and removes the later ones.
- The roster keeps such a guard without a PIN hash, so existing tablet apps show their SOS button on the lock screen.
- Limits, kept rather than letting a deactivated guard write more or listing them off shift:
  - Shifts starting more than 24 hours after the deactivation do not count.
  - The roster lists the guard only while a shift counts: a tablet offline since before the window opened may have no
    button. A long-offline tablet still signs them in, but its SOS is judged by these rules when it arrives.
  - The tablet app offers clock-out only when signed in, and signs a deactivated guard out at the next online status
    check, so an admin usually has to close the open record, once the guard has left the post.
  - A clock-in still queued at the deactivation is refused; the SOS then passes only until shift end plus clock window.
  - An SOS uploaded more than 7 days late loses its time (client limit), is judged at the upload time and is then
    refused unless a shift counts at that moment; the tablet keeps it queued.
  - A device with its tablet credential can backdate `fired_at` into an old shift (flagged `late_sync`, unverified).
