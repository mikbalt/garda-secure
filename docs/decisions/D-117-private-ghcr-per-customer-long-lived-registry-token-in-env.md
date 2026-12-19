---
status: Accepted
date: 2026-12-09
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-117 - Private GHCR, per-customer long-lived registry token in `.env` (TAQ-37 Part 2, resolves TAQ-70 "Released images")

- **Date:** 2026-12-09 - **Status:** Accepted (PR #139, merged). No migration.
- **Context.** Owner lock C = Private (TAQ-37 item 15, recorded in D-112): release images stay private on GHCR and each
  installed host logs in to pull them. This supersedes the "yes (the repository already is public)" recommendation of
  `docs/design-taq-37-update-restore.md:81` and subsumes the "Released images" scope of **TAQ-70**. The companion decisions
  are D-114 (host-agent runs the pull) and the cosign verify (reserved at D-115, landing in the parallel PR 2); this entry
  only covers how a GHCR read-only credential reaches the host.
- **Decision.**
  - **Token shape.** Each customer receives a dedicated fine-grained GitHub PAT scoped **only** to `read:packages` on
    `ghcr.io/<owner>/securepatrol/*`, bound to the `garda-releases-bot` service account. No repo scope, no issues, no actions.
  - **Storage.** `/opt/securepatrol/infra/.env` as `GHCR_TOKEN=…`, mode 0600 (existing convention of `install.sh` set_env +
    gen-env.sh chmod + preflight assertion). No new secret volume; `infra/scripts/deploy.sh:44-48`'s `docker login --password-stdin`
    flow already reads `GHCR_TOKEN` from this env. `GHCR_USER` defaults to `github-actions` (compatible with the GitHub-Actions
    token the CD workflow uses on `deploy.sh`'s login).
  - **Bootstrap.** `install.sh --ghcr-token <token>` writes the value to .env on a first install. An interactive run with no
    flag prompts on /dev/tty; a non-interactive run with no flag **fails closed** with an actionable message (do not silently
    continue). A re-run with `--ghcr-token` is warned and ignored — rotations go through the web UI, not the installer.
  - **Agent loader (`backend/cmd/garda-host-agent/token.go`).** The agent abstracts the token source behind `TokenSource` so a
    future GitHub-App on-demand swap is vendor-side only. The `EnvFileSource` re-reads .env on every call, so a rotation
    propagates WITHOUT an agent restart; this is the `StateTokenRotate` transition of the design-§2.1.5 state machine. The
    loader fails closed on three vectors: missing/empty `GHCR_TOKEN`, docker-binary absent, and a registry that rejects the
    credentials (surface: `ErrTokenMissing` / wrapped exec error). Login always runs with `--password-stdin` so the token
    never crosses the process-list.
  - **Rotation.** Yearly (PAT lifetime cap), driven by a monthly vendor cron that emails the owner 30 days before expiry. The
    platform-admin + fresh-OTP gate on `POST /api/v1/system/update/token` lives on the API side and ships in PR 4; this PR
    only wires the agent-side loader and state entry.
  - **Per-customer, not fleet-shared.** One leaked host re-provisions one customer; a fleet-wide shared token would ruin every
    future pull across every customer and prospect on a single leak.
- **Alternatives considered.**
  (a) **GitHub App on-demand installation token**: superior at scale but requires app-credential custody and a per-pull
  outbound to `api.github.com`; revisit at fleet > ~50 customers. The agent interface (`TokenSource`) is shaped so the swap
  is a vendor-side change only.
  (b) **Shared fleet token**: rejected on blast-radius grounds — one leak compromises every future pull across the fleet.
  (c) **Docker secret volume instead of `.env`**: rejected — `.env` is already the universal secret surface this stack
  operates on (D-034, ci-installer asserts mode 0600); a second channel doubles the custody story for no new boundary.
  (d) **Install proceeds with an empty token** (design-note §2.3.6): rejected for the installer. A customer who skips the
  flag today will fail at the first `docker pull` later with a non-actionable "denied" message; failing closed at install
  time is the actionable path.
- **Consequences.**
  - *Easier*: leak of one customer's host does not touch any other customer's ability to pull; the agent's rotation path
    takes effect without an agent restart.
  - *Harder*: N rotations/year once fleet > 1; a provisioning step is added to the purchase runbook; a rotation UI flow
    needs building (PR 4); the installer now has one more required flag on a bare server.
- **References.** `install.sh` (`--ghcr-token`, `ensure_ghcr_token`, `create_env` set_env GHCR_TOKEN), `infra/.env.example`
  (`GHCR_USER`, `GHCR_TOKEN`), `infra/scripts/deploy.sh:44-48` (existing login flow), `backend/cmd/garda-host-agent/token.go`
  (`TokenSource`, `EnvFileSource`, `RegistryClient`), `backend/cmd/garda-host-agent/main.go` (`StateTokenRotate`,
  `(*agent).rotateToken`), `backend/cmd/garda-host-agent/token_test.go`, `infra/scripts/test-install.sh` (fail-closed +
  warn-ignored cases), `.github/workflows/ci-installer.yml` (passes `--ghcr-token`).
- **Related.** D-096 (installer trust), D-112 (owner choices), D-114 (host-agent architecture, consumer of this loader),
  D-115 (cosign keyless verify, parallel PR 2), D-116 (migration pair gate).
