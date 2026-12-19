---
status: Accepted
date: 2026-12-09
supersedes: [D-111]
superseded_by: []
amends: []
amended_by: []
---
# D-112 - Owner answers on TAQ-37 part 2 (supersedes D-111)
- **Date:** 2026-12-09 · **Status:** Accepted (owner). Supersedes D-111 (PR #130, closed unmerged; its A=0 / B=No /
  C=Public and silence on D did not match these picks). Only D ships in this PR.
- **A = 2 — web-triggered update via a host-agent architecture.** Not in this PR. The host runs a root systemd timer
  that reads one request file the API writes to a dedicated volume and calls `infra/scripts/deploy.sh`; the agent
  checks the version itself. Prerequisites that stay open: a first `vX.Y.Z` release must be cut, images must be
  pullable, release tags must be signed and verified by digest, and every release needs a tested down-migration run
  by the agent. Rules for the request path if built: the request holds a version and nothing else; the agent accepts
  only a release newer than the running one, on `init`, with verified signatures; one update at a time with a minimum
  interval; the API refuses to offer the button while `PLATFORM_ADMIN_REALMS` is empty and requires a fresh
  `platform-admin` sign-in with OTP; every request and result goes to the audit log and ops alerts; off by default,
  enabled on the host. Design and build routed to Architect through the CEO before Builder picks it up.
- **B = No — no restore button in the web UI, ever.** A restore destroys data and needs a person to pick which dump
  and what is lost; it stays on the server with the drills of runbook §5.
- **C = Private — release images are private.** Installed hosts need a long-lived registry token in config. The
  storage shape (how the token lands on the host, how it is rotated, how the agent reads it without the API
  container holding it) is still owner input and is routed to Architect through the CEO.
- **D = Yes — `/health` reports the real `APP_VERSION` now.** Shipped in this PR: `backend/internal/handler/health.go`
  no longer carries the `1.0.0` constant; the version is plumbed from `cfg.AppVersion` (`APP_VERSION` env), the same
  source `GET /system/status` already uses (D-099). `/ready` keeps the same value for symmetry. `dev` builds therefore
  report `dev` instead of a stale number.
- TAQ-37 stays **In progress**: A=2 and C=Private are the open parts.
