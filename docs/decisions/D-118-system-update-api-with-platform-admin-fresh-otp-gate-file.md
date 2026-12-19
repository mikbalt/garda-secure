---
status: Accepted
date: 2026-12-09
supersedes: []
superseded_by: []
amends: [D-114]
amended_by: []
---
# D-118 - /system/update API with platform-admin + fresh-OTP gate, file-drop wire to host-agent, ops_update_stuck alert kind (TAQ-37 Part 2)

- **Date:** 2026-12-09 - **Status:** Accepted (PR #142, merged). No migration.
- **Context.** D-114 picked a host-agent architecture for web-triggered updates and reserved the API side for a later PR;
  this is that PR. The agent skeleton (D-114 / PR #135), cosign verify (D-115 / PR #138) and GHCR token loader
  (D-117 / PR #139) are already merged. The browser-facing routes were deliberately left out of those PRs so the
  platform-admin+OTP gate, request-file wire, SSE tail and audit-log shape could land as one reviewable unit.
- **Decision.**
  - **Routes.** Three handlers on `backend/internal/handler/system.go` (extending the D-099 file, not
    `health.go` which skipjack owns):
    - `POST /api/v1/system/update/plan {target:"vX.Y.Z"}` -> 201 `{request_id}`
    - `POST /api/v1/system/update/apply {request_id}` -> 202 `{request_id}`
    - `GET  /api/v1/system/update/stream?id=<request_id>` -> SSE
  - **Auth gate.** A new `middleware.RequirePlatformAdminFreshOTP(realms, window)` combines three checks and
    short-circuits at the first failure: platform-admin role, realm in `PLATFORM_ADMIN_REALMS`, and `auth_time`
    within `window` (default 10 min via `UPDATE_FRESH_OTP_WINDOW`). It returns 403 when `PLATFORM_ADMIN_REALMS`
    is empty (matches D-099's bar for platform ops; an install that never configured it stays closed). The
    `Principal` struct gains an `AuthTime` field populated from the JWT `auth_time` claim Keycloak emits on
    primary sign-in.
  - **Wire shape (design §2.1.3 single-field wire, kept).** Each verb drops a single JSON file via write-to-`.tmp`
    + rename into `UPDATE_REQUESTS_DIR` (default `/srv/garda-agent/requests`, bind-mounted into the API container
    read-write and into the agent read-only through its own bind). Basename is `<uuid>.<action>.json` so the
    agent's inotify watcher can route without opening the file first. Payload is exactly
    `{request_id, action, target?, actor:"realm/username", requested_at}`; the agent ignores every other field by
    design, so a compromised API that smuggles a `path` or `cmd` cannot escape. `target` is re-validated on the
    API side against the exact same regex `cd-deploy.yml` and the agent's `verify.go` use
    (`^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$`) before any write.
  - **SSE.** `GET /system/update/stream?id=<uuid>` tails `UPDATE_RESULTS_DIR/<uuid>.jsonl` (Fiber's
    `SetBodyStreamWriter` over the standard bufio.Reader loop, 200ms poll when at EOF, 30min watchdog, caller
    context cancels early). Each JSON line becomes a `data:` SSE event. The stream closes on any line whose
    `state` is a terminal state from design §2.1.5 (`applied`, `rolled_back`, `failed_pull`, `failed_verify`,
    `failed_backup`, `needs_human`), on the client disconnecting, or on timeout. nginx: `X-Accel-Buffering: no`.
  - **Audit.** The existing `middleware.Audit` already covers every POST/PUT/PATCH/DELETE under `/api/v1`, so
    plan + apply write to `audit_log` with no new helper. Actor is the platform-admin realm/username. The agent's
    own journald + `/var/lib/garda-host-agent/journal.jsonl` are the second half of the audit chain per D-114
    §2.1.6; keeping the API audit synchronous matches every other admin write in the repo.
  - **Concurrency.** The API does not track in-flight updates: the agent's single `in-progress/` file is the
    serialisation point (design §2.1.5, `pstack:principle-separate-before-serializing-shared-state`). Two
    concurrent POSTs that reach the API both succeed at writing their request file; the agent's state machine
    refuses the second one with a `409 update_in_progress` line to its `results/<id>.jsonl`, which the SSE
    forwards.
  - **Hot-spot discipline (CLAUDE.md:20-22).** `backend/cmd/securepatrol/main.go` is untouched — the handler
    reads `UPDATE_REQUESTS_DIR` / `UPDATE_RESULTS_DIR` / `UPDATE_FRESH_OTP_WINDOW` off `h.Cfg`, so no new wiring
    is needed in the hot-spot `main.go`.
  - **Resolves Architect TBD #3 (Needs_Human alert kind).** New constant
    `notification.EventOpsUpdateStuck = "ops_update_stuck"` appended to `OpsEventTypes`; `GET
    /notifications/ops-event-types` therefore lists it alongside `ops_backup_failed`, so operators can route
    `Needs_Human` through the existing ops alert channels. The agent is the publisher (PR 7+); this PR only
    reserves the kind and makes the UI able to subscribe to it.
- **Alternatives considered.**
  (a) **Unix socket instead of file-drop.** The agent exposes `/update/plan`, `/update/apply`, `/update/stream`
      on its unix socket (PR 1 skeleton). Both channels work; the design doc settled on file-drop for plan/apply
      (§2.1.3) and the task preamble says "If PR 1/2/3 settled file-drop, keep file-drop. Do not invent a second
      channel." PR 1-3 ship the socket as skeleton only; the file-drop request layout is the one carried over
      verbatim.
  (b) **Track in-flight updates on the API side with Redis.** Rejected — the agent's `in-progress/` file is
      already the invariant and adding a Redis flag introduces a second source of truth that can disagree with
      the agent on recovery (D-114 §2.1.5).
  (c) **`platform_admin_required` gate reused as-is.** Rejected — the existing `RequirePlatformAdmin` admits any
      platform-admin when `PLATFORM_ADMIN_REALMS` is empty. For update-triggering we fail closed on empty realms
      (design §2.1.3: "Refuses with 403 while PLATFORM_ADMIN_REALMS is empty"); the new `FreshOTP` guard
      enforces both the empty check and the `auth_time` window. The existing gate stays on `/system/status` and
      the other install-wide reads.
- **Consequences.**
  - *Easier*: the browser flow in PR 5 has a stable API contract; audit log and ops alerting both route through
    the same channels every other admin write already uses; a web client with stale JWTs cannot start an update
    even if it still has a valid bearer.
  - *Harder*: the API container now needs read-write access to `/srv/garda-agent/requests` and read-only access
    to `/srv/garda-agent/results` (compose bind added in PR 7); Keycloak must emit `auth_time` in access tokens
    (Keycloak default), else the gate always 403s.
- **References.** `backend/internal/handler/system.go` (plan/apply/stream handlers + tail loop),
  `backend/internal/handler/handler.go` (route mount), `backend/internal/middleware/auth.go`
  (`Principal.AuthTime`, `RequirePlatformAdminFreshOTP`), `backend/internal/config/config.go`
  (`UpdateRequestsDir`, `UpdateResultsDir`, `UpdateFreshOTPWindow`),
  `backend/internal/notification/notifier.go` (`EventOpsUpdateStuck`),
  `backend/internal/integration/system_update_test.go` (plan + apply + 403 empty-realms + 403 stale OTP +
  SSE ordering and terminal-state close).
- **Related.** D-032 (`PLATFORM_ADMIN_REALMS`), D-099 (status page is the entry point), D-114 (host-agent
  architecture this PR plugs the API side into), D-115 (cosign verify runs after apply), D-116 (migration pair
  gate the `Rolling_Back` state consumes), D-117 (GHCR token loader; rotation UI flow is a follow-up PR).
