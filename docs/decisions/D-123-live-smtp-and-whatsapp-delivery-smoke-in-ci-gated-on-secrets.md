---
status: Superseded
date: 2026-12-11
supersedes: []
superseded_by: [D-164]
amends: []
amended_by: []
---
# D-123 - Live SMTP and WhatsApp delivery smoke in CI, gated on secrets (TAQ-7)
- **Status.** accepted 2026-12-11 (PR #148, which cited D-123 without adding the entry); entry backfilled 2026-12-19
  (TAQ-114) from that PR and its files.
- **Decision.** A `smoke` job in `.github/workflows/ci-backend.yml` runs `backend/internal/notification/smoke_test.go`
  (build tag `smoke`, so the normal unit run never touches it). It drives the registered `email` and `whatsapp` channels
  and `settings.Channels` against a real SMTP server and the Meta WhatsApp Cloud API. Each half runs only when its own
  secrets are set (`SMTP_SMOKE_*`, `WA_SMOKE_*`); without them it is skipped and the job passes. No new config path,
  provider or dependency. docs/ops/notifications.md links the live checklist.
- **Context.** The delivery pipeline (outbox, SOS lane, retries, SMTP and WhatsApp Cloud API, the SOS, missed-SLA and
  monthly-recap triggers) already shipped under D-026 to D-030 and D-051; TAQ-7 only lacked a run against real
  providers. D-131 sends the daily anchor through this pipeline.
