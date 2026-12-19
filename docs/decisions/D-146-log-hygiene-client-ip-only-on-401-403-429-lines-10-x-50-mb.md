---
status: Accepted
date: 2026-12-19
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-146 - Log hygiene: client IP only on 401/403/429 lines, 10 x 50 MB app log cap (~16 days), audit write failures counted
- **Status.** accepted (owner decisions 3, 5 and 6 in `docs/observability.md`, 2026-12-19).
- **Decision.** The API request log keeps the client `ip` only on 401, 403 and 429 lines (UU PDP: an IP is personal data;
  those lines are the ones a security investigation needs). api and notification-worker log to json-file with a size cap of
  10 x 50 MB, about 16 days at one realm's volume; json-file has no time-based expiry, and the owner accepted this cap for
  UU PDP on 2026-12-19. Other services keep 10m x 5. A failed `audit_log` insert increments `sp_audit_write_failures_total`
  besides the error line; the request still succeeds. `audit_log` stays append-only by the trigger from migration 005; no
  hash chain. Release APKs are built with `--obfuscate --split-debug-info`; CI keeps the Dart symbols and the R8
  `mapping.txt` as artifacts next to the APK (90 days), and vendor staff symbolicate crashes with them, never the customer box.
- **References.** `middleware/logger.go`, `middleware/audit.go`, `metrics/metrics.go`, `infra/docker-compose.app.yml`,
  `.github/workflows/ci-mobile.yml`. Links D-030.
