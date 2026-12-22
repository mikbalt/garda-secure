---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: [D-101]
amended_by: []
---
# D-188 - One setup wizard; the checklist page is gone
- **Status.** accepted (2026-12-22).
- **Context.** The Reviewer UX audit (2026-12-22) found two onboarding flows with near-identical names: the
  checklist "Panduan pengaturan" (`/setup`, 6 steps) and the wizard "Pengaturan terpandu" (`/setup/wizard`, 7 steps).
  On the sample data they disagreed: the checklist said "5 dari 6" while the wizard said "Pengaturan selesai". The
  wizard had no alerts or shift step; the checklist required a PIN for every guard, the wizard for one. No Linear
  ticket covers this.
- **Decision.** The wizard is the only setup flow. It gains the checklist's steps "Atur peringatan" and "Susun jadwal
  shift" after the test patrol; each shows what exists and opens the form on its own page. Its "Satpam dan PIN" step
  is done only when every active guard has a PIN. The checklist page is deleted; `/setup` redirects to
  `/setup/wizard`, and the sidebar entry is renamed "Pengaturan terpandu". The sidebar card and the dashboard strip
  compute the wizard's own steps (`onboardingSteps`, without the client step) and name its next step instead of
  showing a count. Web only: no API or schema change.
- **Consequences.** The card, the strip and the wizard always agree on whether setup is finished and on the next step.
  A location is not "set up" until it has an alert rule and a shift pattern. The sales-guide screenshot `web-setup.png`
  still shows the old checklist until the guide shots are regenerated.
