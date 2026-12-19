---
status: Accepted
date: 2026-12-19
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-152 - The backend owns tunable defaults; compose and .env.example do not repeat them (TAQ-106)
- **Status.** accepted (2026-12-19).
- **Context.** About 47 backend defaults lived in Go, as `${VAR:-default}` fallbacks in the compose files, as active
  lines in `infra/.env.example` and as zero-value fallbacks in `jobs` and `notification`. `gen-env.sh` copies
  `.env.example` into each server's `.env`, so a later default change never reached an installed server, and the copies
  had drifted (`TRUSTED_PROXIES` ignored a custom `SP_DOCKER_SUBNET`; a compose comment listed 4 rate limits for 5 vars).
- **Decision.** `config.Defaults()` (env name -> value) is the only copy; `Load` reads every tunable through it
  (env, else default; empty = unset), and `cmd/signer` takes `SIGNER_INTERVAL` from it. Compose passes a tunable as a
  key without a value (`LOG_LEVEL:`): set in `.env` = passed, unset = absent, so the backend default applies (no empty
  string, no compose warning). `.env.example` shows tunables as `# NAME=default`. The scheduler and notifier read the
  loaded config without fallbacks; `BACKUP_TIMEOUT=0` still means the default, now decided in `Load`. Deployment
  facts the stack sets on purpose stay: `MINIO_PUBLIC_USE_SSL`, `MINIO_BUCKET_*`, `BACKUP_TZ` (other services read them),
  `TRUSTED_PROXIES` (now `${SP_DOCKER_SUBNET}`), `PORT`, `WORKER_HTTP_ADDR`, `WORKER_SHUTDOWN_TIMEOUT`.
  `TestNoFrozenDefaults` fails when `.env.example` or a compose file sets any other key of `Defaults()`, or documents
  a different value.
- **Consequences.** No effective value changes on a fresh install. Existing servers keep their frozen `.env` lines
  until an operator deletes them (release notes). The zero-value option defaults of `db`, `kcadmin` and `fieldauth`
  stay: production passes loaded values, integration tests rely on them, and an explicit `0` in the environment
  reaches them.
- **References.** `backend/internal/config/{defaults,defaults_test}.go`, `infra/docker-compose.app.yml`,
  `infra/.env.example`, `docs/release-notes.md`.
