---
status: Accepted
date: 2026-12-23
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-199 - Tablet QR pairing as built: pair-token core, redeem route, web modal, tablet pair screen
- **Status.** Accepted (2026-12-23, TAQ-157). Records how D-194 and D-195 were built for the tablet; nothing for
  the guard phone (D-196, TAQ-158) is in it.
- **Context.** D-194 designs one pair token for tablets and guard phones; D-195 says how a tablet uses it. TAQ-157
  builds the shared core plus the tablet path only: no guard-scoped token, no phone code, no options beyond the
  design.
- **Decision.**
  - **Schema (migration 030).** `pair_tokens` holds the D-194 columns the site scope needs: `code_hash` (SHA-256,
    unique), realm, `scope` (CHECK `site` only), `site_id`, `created_by`, the four timestamps, `install_id_hash`,
    `device_label` (1-60), `device_id`, plus the D-194 consistency CHECKs. The guard columns and the `guard` scope
    come with TAQ-158 in their own migration.
  - **Core (`internal/pairing`).** `Code` (10 Crockford base32 chars from `crypto/rand`, displayed `ABCDE-FGHJK`,
    parsed ignoring case, dashes and spaces, O to 0, I/L to 1) prints as `[redacted]` in logs and JSON. A sealed
    state type (`Open`, `Cancelled`, `Scanned`, `Denied`, `Approved`, `Expired`, `ApprovalExpired`) is computed
    from the row and the time; every write is one conditional `UPDATE` with the time passed from Go. The first
    scan is the serialization point (`scanned_at IS NULL AND cancelled_at IS NULL AND expires_at > now`); a later
    redeem locks the row and compares install hashes with `subtle.ConstantTimeCompare`. Windows: scan 10 min,
    Setujui/Tolak 5 min after the scan (only `created_by`), collect 10 min after Setujui.
  - **Routes.** `POST/GET/DELETE /pair-tokens[/:id]`, `/approve`, `/deny` for `admin, supervisor`; another user
    gets 404 for a token they did not issue. `POST /api/v1/pair/redeem` is public, takes at most 4 KiB, and
    answers malformed input with one `invalid_body`; an unknown code adds a strike (Redis, 20 per IP per 10 min,
    then 429). Collect creates or reuses the Keycloak user found by attribute `pair_token_id`, resets its random
    32-char password, runs the password grant for an offline token on `securepatrol-tablet`, and inserts an
    **active** device. Keycloak errors answer 503 `kc_unavailable`, and the next poll finishes the step. Revoking
    a device disables its Keycloak user and ends its sessions. Daily retention deletes tokens older than 7 days.
  - **Mapping of D-194 errors.** A cancelled token answers 410 `pair_code_expired` (cancel is "dead before scan").
    `DELETE` after a scan answers 409 `pair_code_used`. A second install, and the first install after its collect
    window, both get 409 `pair_code_used`. `client` must be `"tablet"`; any other value is `invalid_body` until
    TAQ-158 adds `"phone"` and `pair_wrong_device`.
  - **Audit.** The scan writes an explicit `pair_scanned` row (the public route has no audit middleware). Issue,
    Setujui, Tolak and cancel are audited by the route audit middleware as `POST /api/v1/pair-tokens`,
    `.../approve`, `.../deny`, `DELETE ...`, with the token id as resource id. No code or refresh token reaches
    the audit log (integration-tested); handlers log the token id only.
  - **nginx.** Zone `sp_pair` (20 r/min per IP, burst 10) and `access_log off` on `= /api/v1/pair/redeem`;
    `access_log off` on `^~ /pair/` in the edge and in the web container.
  - **Web.** "Pasang tablet" on Lokasi & Perangkat > Perangkat and in the onboarding wizard opens a modal: it
    issues one token, shows the QR, the code and the URL with countdowns, polls every 2 s, and shows the device
    label with Setujui / Tolak once scanned. Closing it cancels an unscanned token. The demo mock simulates a scan
    after 4 s. The `DeviceAccounts` card is no longer rendered.
  - **Tablet.** One pair screen replaces server setup and device login: "Pindai QR pemasangan" (camera) or
    "Ketik kode", then "Menunggu persetujuan di layar pemilik" with a 2 s poll. The server is the origin of the
    scanned URL (`https` only, no user info, query or fragment, path exactly `/pair/<code>`). A typed entry must be
    the address shown under the QR (`host/pair/CODE`); a bare code is accepted only when the APK has a preset
    server, because the generic APK has nowhere else to learn the host. The install id is 16 random bytes kept in
    secure storage. The enrollment answer is checked (kind, realm name, token endpoint under the trusted Keycloak
    URL for that realm) before its refresh token is adopted. 429, 5xx and network errors keep waiting; the poll
    rate exceeds the nginx zone, so some polls get 429 by design.
- **Tests.** Every TLA+ invariant that touches this code has an integration test (`internal/integration/pairing_test.go`):
  scan after the window (NeverScannedLate), Setujui after 5 min (NeverApprovedLate), no credential before
  Setujui (NoCredentialWithoutApproval), a second install and a collect after the window (OneDeviceGetsTheCredential,
  replay), cancelled and denied tokens stay dead (TokenNeverReopens, DeadStaysDead), revoked device's Keycloak user
  disabled (RevokedStaysRevoked), another realm's site and another admin's token (wrong site). OneActivePhonePerGuard
  is phone-only.
- **Follow-ups (not in this change).** Remove `POST /device/register`, the `pending` device status and its admin
  approve path; remove `/device-accounts`, `DeviceAccounts.tsx` and the `manageDeviceAccounts` capability; drop the
  device-password alternative in the supervisor gate; drop the `SECUREPATROL_CA_PEM` bundle (D-197); stop the
  "reactivate" action on a revoked device (RevokedStaysRevoked); weekly job removing `device-*` Keycloak users
  with no device row; named audit actions (`pair_issued`, `pair_approved`, ...) if the audit view needs them.
