---
status: Accepted
date: 2026-12-22
supersedes: [D-123]
superseded_by: []
amends: []
amended_by: []
---
# D-164 - Live alert smoke is a local pre-release script, not CI (supersedes D-123)
- **Status.** accepted (2026-12-22, TAQ-7 follow-up).
- **Context.** D-123's `smoke` job in `ci-backend.yml` live-sent through SMTP and WhatsApp only when 12
  `SMTP_SMOKE_*` / `WA_SMOKE_*` repository secrets were set. They never were, so every run passed by skipping and
  proved nothing. It was not a required check.
- **Decision.** The `smoke` job is deleted; CI never live-sends. A human runs `scripts/smoke-alerts.sh` once before a
  release (runbook: docs/ops/notifications.md, "Pre-release live-alert smoke"). It reads the same vars from the
  environment (template `scripts/.env.example`), exits non-zero naming the first of the 10 required vars that is unset
  or `CHANGE_ME` (port and API URL keep their defaults), and runs the unchanged
  `backend/internal/notification/smoke_test.go` (`//go:build smoke`). The mocked channel and worker tests
  (`dryrun_test.go` and the rest of the default `go test ./...`) keep covering the alert paths in CI.
- **Consequences.** No GitHub secrets for SMTP or WhatsApp. Nothing in CI compiles the `smoke` build tag, so a
  signature change that breaks `smoke_test.go` shows up when the script is run.
