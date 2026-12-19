---
status: Accepted
date: 2026-12-10
supersedes: []
superseded_by: []
amends: [D-114]
amended_by: []
---
# D-120 - Host-agent IPC uses pinned GID 10100 (`garda-api`) shared between the API container's `app` user and the `garda-host-agent` system user; `/srv/garda-agent/{requests,results}` are mode 2770 SGID (TAQ-37 Part 2)

- **Date:** 2026-12-10 - **Status:** Accepted (PR #146, merged). No migration.
- **Context.** PRs 1-6 of TAQ-37 Part 2 shipped the host-agent (D-114), the cosign keyless verify (D-115),
  the GHCR token flow (D-117), the `/system/update/{plan,apply,stream}` API (D-118) and the web UI (D-119).
  The API container writes single-field request files under `UPDATE_REQUESTS_DIR=/srv/garda-agent/requests`
  and tails the agent's per-run JSONL under `UPDATE_RESULTS_DIR=/srv/garda-agent/results` for SSE. Those
  paths were not bind-mounted into the container yet, and `backend/Dockerfile:29` created the `app` user
  with Alpine `-S` (dynamic UID/GID) while `install.sh:383-385` (PR 1) chowned the agent dirs to
  `garda-host-agent:garda-host-agent` mode 0750 — unreachable from the container. §2.1.4 of the design note
  said the agent is "member of `docker` group only"; §2.1.6 referenced an `api-group` that was defined
  nowhere. Owner-routed question to Architect 2026-12-10 picked a pinned shared GID.
- **Decision.**
  - **Pinned UID/GID.** `backend/Dockerfile` creates `app:app` with fixed UID/GID 10100
    (`addgroup -g 10100 -S app && adduser -S -G app -u 10100 …`). 10100 sits above the typical Alpine
    system range (100-999) and below dynamic users (1000+) so it does not collide with
    `garda-host-agent` (<1000).
  - **Shared host group.** `install.sh:install_host_agent` creates a system group `garda-api` at GID 10100
    (`groupadd -g 10100 -r garda-api`), adds `garda-host-agent` to it, and chowns
    `/srv/garda-agent/{requests,results}` to `garda-host-agent:garda-api` mode **2770** (SGID). SGID forces
    files written by either side to inherit group `garda-api`, so the API's `app` (primary gid 10100) can
    read files the agent wrote and the agent can read files the API wrote regardless of writer's primary
    group. The `in-progress/` directory stays agent-only (0750) — the API never binds it.
  - **systemd unit.** `infra/systemd/garda-host-agent.service` adds `garda-api` to `SupplementaryGroups`
    (`SupplementaryGroups=docker garda-api`); `ReadWritePaths=/opt/securepatrol /srv/garda-agent
    /var/lib/garda-host-agent` already covers the subdirectories.
  - **Compose wire.** `infra/docker-compose.app.yml` bind-mounts the two paths into the API container at
    the same in-container paths the handler already reads from `h.Cfg.UpdateRequestsDir`
    (`/srv/garda-agent/requests`, read-write) and `h.Cfg.UpdateResultsDir` (`/srv/garda-agent/results`,
    read-only — the API only tails, never writes). `create_host_path: true` keeps `make up` on a fresh
    local checkout from failing on the mount itself; permissions remain the installer's responsibility.
- **Alternatives considered.** (A) Chosen (pinned shared GID). (B) Run the API container as
  `garda-host-agent`'s UID via compose `user:` — rejected: collapses the API container's trust zone into
  the host-agent's identity, so a compromised API container inherits the agent's host identity and
  invalidates the "API container never touches Docker" guarantee of §2.1.3 + §6 threat #2. (C)
  World-writable 1777 on the shared dirs via tmpfiles.d — rejected: widens the attack surface from
  "compromised API container can request an update" to "any host process can request an update";
  explicitly forbidden by the task ("no permission relaxation"). Supersedes the §2.1.4 "docker group
  only" wording and renames §2.1.6's `api-group` to `garda-api` for consistency.
- **Consequences.**
  - *Easier*: operators run `install.sh` once and the API container reaches the agent on first boot; no
    docker-socket mount; no host-wide write permission on the shared dirs; one-line Dockerfile pin is the
    only container change.
  - *Harder*: the `app` user's UID is now a baked-in number — containers running alongside this image on
    a Linux host that allocates UID 10100 to another system user will see the collision. GID 10100 must
    not be reused for anything else in a future installer step. The systemd unit's
    `SupplementaryGroups=docker garda-api` only takes effect on units that re-exec after `install.sh`
    updates the group membership; a fresh install does `systemctl enable --now` after chown, so this is
    automatic, but an operator who installs the agent manually must `systemctl restart garda-host-agent`.
- **Smoke-test.** Fresh `make up` on a host that has run `install_host_agent`: `curl -X POST
  /api/v1/system/update/plan -d '{"target":"v0.1.0"}'` returns a `request_id`; `ls -lan
  /srv/garda-agent/requests/` shows a file owned by `10100:10100` mode 0640; the agent's
  `journalctl -u garda-host-agent` shows `inotify` picking it up; `GET
  /api/v1/system/update/stream?id=<request_id>` forwards the agent's JSONL lines to SSE until the
  terminal state. (Run on an Ubuntu VM with Docker; dev machines without the installer skip the mount
  because Docker Desktop host paths do not exist.)
- **References.** `backend/Dockerfile:29` (pinned UID/GID 10100), `install.sh:install_host_agent`
  (group + chown), `infra/systemd/garda-host-agent.service` (`SupplementaryGroups`),
  `infra/docker-compose.app.yml` (api service `volumes`), `backend/internal/handler/system.go:141-173`
  (writer; mode 0640 comment pointing to this entry), `backend/internal/config/config.go:165-166`
  (in-container defaults), Architect note at
  `C:/Users/admin/.orca/bots/architect/memory/garda-host-agent-and-private-images.md` §2.1.3-§2.1.6.
- **Related.** D-114 (host-agent architecture; this PR completes its deployment surface), D-117 (shares
  the same bind directory for the `token-rotate.json` request), D-118 (writer of the request files),
  D-119 (web UI that drives the plan/apply flow).
