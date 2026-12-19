---
status: Accepted
date: 2026-12-09
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-119 - Web UI: Prepare update / Apply update with SSE subscriber (TAQ-37 Part 2)

- **Date:** 2026-12-09 - **Status:** Accepted (PR #144, merged). No migration.
- **Context.** D-118 landed the three `/system/update/*` routes on the API. This PR is the browser side of that
  contract: the operator sees the available release on *Settings → System status* and drives the host-agent
  (D-114) to install it, without logging in to the server. The agent still owns the state machine; the UI only
  subscribes.
- **Decision.**
  - **Capability.** A new `startUpdate` capability (`platform-admin` only) and a `canStartUpdate(roles,
    authTimeMs, now?)` helper in `web/src/lib/roles.ts`. The button is **hidden** (not disabled) when either
    the role is missing or Keycloak's `auth_time` is older than `FRESH_OTP_WINDOW_MS` (10 min, matches
    `UPDATE_FRESH_OTP_WINDOW` on the backend). `useAuth().canStartUpdate()` wires `auth_time` into the hook; a
    stale sign-in cannot even open the panel, so the operator sees "sign in again" before a 403, not after.
  - **Panel component.** New `web/src/pages/settings/SystemUpdateTab.tsx` exports `SystemUpdatePanel({target,
    onClose})`. On mount it `POST /system/update/plan {target}` and opens the SSE. On the `planned` event the
    *Apply update* button surfaces; on click the panel `POST /system/update/apply {request_id}`. Each SSE line
    is rendered as a timeline row with a state label and optional message.
  - **SSE subscriber.** `web/src/api/updateStream.ts` opens `GET /system/update/stream?id=…` via `fetch` with
    the Keycloak bearer (axios does not stream in the browser), splits on blank-line SSE frames, parses each
    `data:` payload, and dispatches `onEvent`. It closes on terminal state, server EOF, 403, or caller
    `close()`. `useEffect` cleanup calls `close()`, so unmount terminates the stream cleanly (a leftover
    ReadableStream would otherwise keep a connection open until the browser decides).
  - **403 render path.** A 403 on plan/apply or on the stream renders a translated banner (`forbidden` or
    `stale`) with a Close button and no retry. The operator either configures `PLATFORM_ADMIN_REALMS` on the
    server (D-118) or re-authenticates with OTP; the UI does not loop.
  - **i18n.** `sys.up.*` keys in `system.en.ts` and `system.id.ts`, parity-locked by the existing
    `parity.test.ts`. Progress labels mirror the agent's state machine (D-114 §2.1.5) so a reviewer can map UI
    lines to the TLA-ish diagram directly.
  - **Demo mode.** The axios mock adapter answers plan + apply, and `registerDemoScript` feeds the SSE helper a
    scripted timeline `pulling → verifying → backing_up → applying → applied` on ~500 ms cadence. `npm run e2e`
    exercises the happy path under the production CSP without a backend.
  - **No new deps.** React 19 + Tailwind + axios + `fetch` only; no `eventsource` polyfill (browsers have it
    natively, but we need `Authorization` headers which `EventSource` cannot send, so fetch+ReadableStream is
    the simpler single path).
- **Alternatives considered.**
  (a) **Separate `/system/update` route in `web/src/App.tsx`.** Rejected — the panel is a leaf of
      *Settings → System status* (D-099) and never stands on its own; a top-level route doubles the
      navigation story for zero gain.
  (b) **`EventSource` for SSE.** Rejected — cannot attach `Authorization: Bearer <jwt>`; adding
      `?access_token=` to the URL would leak the token into nginx + journald logs on the production stack.
  (c) **Client-polled progress against `GET /system/update/stream` wrapped in axios.** Rejected — axios has
      no streaming response in the browser, so wrapping it would mean polling with offsets the backend does
      not expose. SSE is the contract D-118 shipped.
  (d) **Client-side check against `PLATFORM_ADMIN_REALMS`.** Rejected — the web has no reliable signal for
      whether the realm is listed server-side; the backend 403 is the source of truth and the fresh-OTP
      client gate prevents the common "operator forgot to re-OTP" case before it 403s.
- **Consequences.**
  - *Easier*: operators drive a release end-to-end from one tab; no SSH required for the happy path; the
    demo build provides the feature to prospects without a backend; unit + e2e tests prove the plan→apply
    sequence and the 403 render path without needing the host-agent.
  - *Harder*: the web and backend are now coupled through the `SystemUpdateEvent` shape (states mirror the
    agent). Any new agent state must land in `web/src/types/index.ts` + both i18n dictionaries in lockstep.
    This is enforced by the parity test, not by a type reference against the Go source.
- **References.** `web/src/lib/roles.ts` (`startUpdate`, `canStartUpdate`, `FRESH_OTP_WINDOW_MS`),
  `web/src/keycloak.ts` (`getAuthTime`), `web/src/hooks/useAuth.ts` (`canStartUpdate()`),
  `web/src/api/updateStream.ts` (SSE subscriber + demo synthesiser),
  `web/src/pages/settings/SystemStatusTab.tsx` (CTA),
  `web/src/pages/settings/SystemUpdateTab.tsx` (panel),
  `web/src/types/index.ts` (`SystemUpdateEvent`, `SystemUpdatePlan`, `SystemUpdateApply`),
  `web/src/i18n/system.en.ts` + `system.id.ts`,
  `web/src/demo/mockApi.ts` (plan + apply handlers),
  `web/e2e/features.spec.ts` (happy-path e2e),
  `web/src/pages/settings/SystemUpdateTab.test.tsx` (plan + apply + 403 render path + stream close).
- **Related.** D-032 (`PLATFORM_ADMIN_REALMS`), D-099 (entry point), D-114 (host-agent state machine
  mirrored by the UI), D-115 (cosign verify is a `verifying` line), D-117 (GHCR token loader; rotation UI
  flow is a follow-up PR), D-118 (API routes this PR consumes).
