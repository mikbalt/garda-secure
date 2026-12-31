---
status: Accepted
date: 2026-12-08
supersedes: []
superseded_by: []
amends: []
amended_by: [D-188]
---
# D-101 - Guided onboarding wizard (TAQ-36)
- **Date:** 2026-12-08 · **Status:** Accepted
- `/setup/wizard` (admin) leads through client company, location, patrol route, guard and PIN, tablet, QR print and a test patrol.
  The checklist at `/setup` stays and links to it, and the first-run Welcome screen starts it. Web only: no API or schema change.
- It opens the same dialogs as the normal screens and works on the location of the global selector.
- Progress is read from the server, so another browser resumes it. Only three things are kept in the browser: the client picked
  before the location exists, "set up a new location", and which QR sheets were sent to print.
- The client step shows only when `GET /clients` does not answer `clients_disabled` or `vendor_admin_required` (D-097). It can be
  skipped and creates clients without a home realm. A new location gets the client with `POST /sites` `client_org_id`; an existing
  one without a client can be put under one (`PUT /sites/:id/client`). When the step is absent the wizard says why and names the runbook.
- `VENDOR_REALM` is empty by default, so a default install has no client step, and enabling it needs the command line. The default
  is an owner choice and is not changed here.
- "Set up a new location" is dropped when the selector changes or a location appears, and the list is re-read before the create form.
- The tablet step does not move on by itself: the one-time tablet password is shown inside it.
- The test patrol is a completed session with at least one scan on an active route, made on the real tablet; the wizard polls for
  it and looks back 60 days. There is no simulated patrol: it would write records into the append-only chain.
