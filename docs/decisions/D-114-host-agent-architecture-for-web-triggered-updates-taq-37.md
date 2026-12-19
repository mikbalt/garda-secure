---
status: Accepted
date: 2026-12-09
supersedes: []
superseded_by: []
amends: []
amended_by: [D-118, D-120]
---
# D-114 - Host-agent architecture for web-triggered updates (TAQ-37 Part 2)

- **Date:** 2026-12-09 · **Status:** Accepted (PR #135, merged). No migration.
- **Context.** Owner lock on TAQ-37 item 15 picked option 2 of `docs/design-taq-37-update-restore.md:76` (web-triggered via host-agent) against the design-recommended option 0. The admin-only *Settings -> System status* page (D-099) gains a **Prepare update** -> **Apply update** flow.
- **Decision.** A new `garda-host-agent` runs as a dedicated non-root system user on the Ubuntu host under systemd, member of the `docker` group only, with `NoNewPrivileges=yes`, `ProtectSystem=strict`, empty `CapabilityBoundingSet`, an empty shell, and a hardcoded workdir of `/opt/securepatrol`. The API container and the agent speak REST over a Unix domain socket at `/run/garda-host-agent.sock` (0660), with SSE for progress. Illegal states are made unrepresentable by a single `in-progress/` file on `/srv/garda-agent/`. A second concurrent update request is refused 409. Platform-admin + a fresh OTP sign-in is required at the API before any plan or apply. State machine: `Idle -> Planned -> Pulling -> Verifying -> Backing_Up -> Applying -> Applied | Rolling_Back -> {Rolled_Back | Needs_Human}`. Audit logs: journald + an append-only `/var/lib/garda-host-agent/journal.jsonl`, plus the API-side audit log for the human action.
- **Note.** socket inode owned by systemd via socket activation; agent runs non-root and receives the fd via LISTEN_FDS.
- **Alternatives considered.** (a) **sidecar container with `docker.sock`**: rejected -- an API bug becomes host takeover (same reason as the "option 3" row of `docs/design-taq-37-update-restore.md:38`). (b) **exec-in-container via SSH or a privileged helper**: rejected -- needs a listener on the host at least as privileged as option 2 with none of its auditability.
- **Consequences.**
  - *Easier*: single operator can trigger an update from the browser without SSH; audit trail per-update; failure rollback is codified not verbal.
  - *Harder*: one more component to version and sign; the installer gains an agent-install step; the agent itself is a new privileged target and must be reviewed as such.
- **References.** `install.sh` (install path), `infra/scripts/deploy.sh:1`, `backend/internal/handler/system.go:13` (status page), `docs/design-taq-37-update-restore.md:37-39, 54-58`.
- **Related.** D-099 (status page is the entry point), D-032 (`PLATFORM_ADMIN_REALMS`), D-112 (`/health` reports the real `APP_VERSION`, PR #133), D-113 (prior tail), D-115 (cosign keyless verify this agent's `Verifying` state consumes), D-116 (migration pair gate this agent's `Rolling_Back` state consumes).
