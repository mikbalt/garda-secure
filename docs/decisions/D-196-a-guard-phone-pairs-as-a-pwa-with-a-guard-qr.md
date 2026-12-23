---
status: Accepted
date: 2026-12-23
supersedes: []
superseded_by: []
amends: []
amended_by: [D-201]
---
# D-196 - A guard's own phone pairs as a PWA with a guard QR; a server-side session cookie, the guard PIN at open, patrol and SOS only
- **Status.** Accepted (2026-12-23, TAQ-158; owner answers relayed by the CEO the same day). Uses the pair token of
  D-194 with scope `guard`, including the supervisor's Setujui after the scan. Every install has a Let's Encrypt
  certificate (D-197), which a service worker and "Add to home screen" need.
- **Context.** A guard should patrol with their own Android phone, without installing an APK. Guards are database
  records with a PIN (D-001, D-018), not Keycloak users.

## Decision

- **Credential: an opaque session, not Keycloak.** A browser has nowhere safe to keep a long-lived Keycloak token:
  JavaScript storage is open to XSS, and Keycloak's SSO cookie lasts at most one session (10 h in the realm
  template). Holding the Keycloak token in the API behind a cookie would be this same session with an extra hop.
  So the phone gets a 256-bit random secret in a cookie, and the API stores only `sha256(secret)`:
  `__Host-garda_phone=<secret>; Path=/; Secure; HttpOnly; SameSite=Strict; Max-Age=2592000`.
- **Lifetime, no rotation.** The session lasts 30 days idle. On use, the API moves `expires_at` forward and
  re-sends the cookie, at most once a day. It is not rotated: rotation combined with an offline queue brings back
  the lost-answer race, and since the API looks the session up on every request, revoking it already takes effect
  at once.
- **CSRF.** The cookie is `SameSite=Strict`, and every phone write must carry `X-Garda-Client: phone`. A cross-site
  form cannot set that header without a CORS preflight, which the API refuses.
- **One active phone per guard.** When the phone collects its credential after Setujui, the API revokes the guard's
  previous phone (`revoked_reason = 'replaced'`) in the same transaction; a partial unique index (below) enforces
  it. A lost or new phone needs one new QR and one Setujui, and the old phone stops working at its next request.
- **Guard PIN at open.** The PWA asks for the guard's PIN at every launch and after 15 minutes in the background,
  like the tablet's lock screen. SOS stays reachable from the PIN screen without the PIN (D-039).
  - **Online:** the PIN goes to `POST /device/guard-sessions`, which now also accepts a phone. The server checks
    it with D-036's lockout (5 wrong attempts lock the guard for 15 minutes, counted across devices) and returns the
    12 h guard token; records carry it and count as verified.
  - **Offline:** the PWA checks the PIN against the guard's own bcrypt hash. It receives that hash from
    `GET /device/roster`, which for a phone returns only its own guard. Records made this way go without a guard
    token and are flagged `guard_unverified`, exactly like an offline unlock on a tablet (D-036).
  - The PIN is set by an admin as today (`PUT /guards/:id/pin`); when the guard has no PIN yet, the pairing modal
    says so and disables Setujui until an admin sets one.
- **Scope of the phone in v1: patrol and SOS only.** The phone can read today's routes and checkpoints, start and
  end a patrol, scan, take the photo for a damaged QR, and send SOS. No clock-in or clock-out, no hours view, no
  incidents, no reports. Every other field route refuses a phone.

## Web: a separate small entry, `jaga.html`

- A second Vite entry in `web/` (a multi-page build), which nginx serves for `/pair/*` and `/jaga/*`.
  - It has no keycloak-js, its own manifest (`/jaga/manifest.webmanifest`, scope `/jaga/`, `display: standalone`)
    and its own service worker (scope `/jaga/`).
  - It shares the API client, i18n and `lib/media.ts` with the dashboard, under the same CSP.
  - The QR scanner is `BarcodeDetector` (Chrome Android) with a bundled WASM fallback; nothing loads from a foreign origin.
- **`/pair/<code>`** shows "Pasang HP ini untuk patroli" and one button.
  - The button POSTs the scan; the page never scans on load, because of link previews (D-194).
  - Then the page shows "Tunjukkan layar ini ke supervisor: menunggu Setujui".
  - After Setujui it moves to `/jaga/`, where the guard sets up the PIN unlock and sees the install help.
- **Install prompt.** Chrome Android fires `beforeinstallprompt` once the manifest, a service worker with a fetch
  handler and a valid HTTPS certificate are in place; the page then shows "Pasang di layar utama".
  - Samsung Internet does not fire it reliably, so the page shows two illustrated steps for its menu ("Tambahkan
    halaman ke" > "Layar Utama").
  - The app works the same in a plain browser tab; installing only adds the icon.
  - The PWA asks for `navigator.storage.persist()` so Android does not evict the outbox. iOS is out of scope.
- **Offline first.**
  - Today's data (`GET /device/routes`, `/device/shifts`, the guard's own roster entry, server time) is cached in
    IndexedDB with an ETag.
  - Actions go to an IndexedDB outbox with client UUIDs (D-006): SOS first, then oldest first.
  - Sending runs while the app is open, on the `online` event and every 30 s, plus Background Sync where the browser
    has it.
  - A request times out after 20 s, retries back off from 5 s to 5 min, and a 429 honours `Retry-After`.
  - A photo is reduced to at most 150 KB on the phone and goes after its scan's JSON.
  - The server's insert-or-get on the client id (D-157) makes every retry safe on a very slow connection.

## API

- **Auth.** When there is no `Authorization` header, the global auth middleware accepts the phone cookie plus
  `X-Garda-Client: phone`.
  - It resolves the session (`revoked_at IS NULL AND expires_at > now()`).
  - It checks the guard the way `RequireGuard` does today (active, works at the site; D-170 rules for deactivated
    guards).
  - It sets a phone principal with no roles, so every route behind `RequireRoles` refuses it by default.
- **Field actor.** The field middlewares (`RequireGuard`, `RequireDutyGuard`, `RequireSOSGuard`, ...) set one value,
  which handlers read instead of `GetDevice` + `GetGuard`. Callers move to it first, then the old getters go:

  ```go
  type FieldActor struct {
      Realm  string
      SiteID uuid.UUID
      Guard  *model.Guard
      Proof  GuardProof // sealed: ProofPIN{*fieldauth.GuardAuth} | Unverified{}
      Via    Via        // sealed: ViaTablet{DeviceID} | ViaPhone{PhoneID}
  }
  ```

- **Routes.** Collection after Setujui (D-194) answers `{kind:"phone", guard:{id, name}, site:{id, name,
  time_zone}}` and sets the cookie.
  - The phone uses the existing field routes, each one allowed for `ViaPhone` explicitly: `/device/routes`,
    `/device/shifts`, `/device/status`, `/device/roster` (own guard only), `/device/guard-sessions`, the patrol,
    scan and photo routes, and `/sos`.
  - The clock-in, clock-out and attendance routes refuse `ViaPhone` with 403 `phone_not_allowed`.
  - New routes for the web: `GET /guards/:id/phones` and `DELETE /guard-phones/:id` (admin, supervisor). The names
    are chosen so that no Fiber prefix overlaps `/phone`.

## Data model

```sql
CREATE TABLE guard_phones (
  id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  keycloak_realm TEXT NOT NULL,
  guard_id       UUID NOT NULL REFERENCES guards(id) ON DELETE CASCADE,
  site_id        UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
  secret_hash    BYTEA NOT NULL UNIQUE,
  label          TEXT NOT NULL,                       -- "Chrome, Android 14"
  paired_via     UUID NOT NULL REFERENCES pair_tokens(id),
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  last_seen_at   TIMESTAMPTZ,
  expires_at     TIMESTAMPTZ NOT NULL,
  revoked_at     TIMESTAMPTZ,
  revoked_reason TEXT CHECK (revoked_reason IN ('supervisor', 'replaced', 'guard_deactivated')),
  CHECK ((revoked_at IS NULL) = (revoked_reason IS NULL))
);
CREATE UNIQUE INDEX guard_phones_one_active ON guard_phones (guard_id) WHERE revoked_at IS NULL;
ALTER TABLE pair_tokens ADD FOREIGN KEY (guard_phone_id) REFERENCES guard_phones(id);
```

Deactivating a guard (D-170) revokes their phone with `guard_deactivated`.

## Sequence

```mermaid
sequenceDiagram
  actor Sup as Supervisor
  participant Web
  participant API
  actor Guard
  participant PWA as Phone browser (jaga)
  Sup->>Web: Pasang HP petugas (guard, site)
  Web->>API: POST /pair-tokens {scope: guard}
  API-->>Web: code, url
  Guard->>PWA: camera scans QR, opens https://host/pair/CODE
  Guard->>PWA: taps "Pasang HP ini untuk patroli"
  PWA->>API: POST /pair/redeem {code, install_id, client: phone}
  API-->>PWA: 202 awaiting_approval
  Web-->>Sup: "Chrome, Android 14 baru saja memindai" [Setujui] [Tolak]
  Sup->>Web: Setujui
  Web->>API: POST /pair-tokens/:id/approve
  PWA->>API: POST /pair/redeem (poll, same install_id)
  API->>API: revoke previous phone, INSERT guard_phones (one tx)
  API-->>PWA: Set-Cookie __Host-garda_phone, guard, site
  PWA->>PWA: register service worker, cache today, offer install
  Guard->>PWA: PIN, then patrol; scans queue in IndexedDB
  PWA->>API: POST scans (cookie + X-Garda-Client + guard token) when online
```

## Revoked mid-shift: what the guard sees

- While offline, the phone cannot know about the revocation and keeps working.
- On the next request the API answers 401 `phone_revoked`, with two exceptions:
  - records with an event time before `revoked_at` are still accepted (within D-006's 7-day window, flagged
    `device_revoked_later`), so a shift's queued scans are not lost;
  - SOS is always accepted (D-110, D-167).
- The PWA then sends what is left, clears its local data and shows one full screen: "HP ini sudah dilepas oleh
  supervisor. Semua data sudah terkirim. Minta QR baru jika perlu." If some items could not be sent, it shows their
  number instead.
- A phone replaced by a new pairing sees the same screen with "HP ini diganti oleh HP baru".

## State machine

The token, the supervisor's Setujui and the "one active phone per guard" rule follow D-194's chart. The phone session
goes from active to revoked (by a supervisor, replaced by a new pairing, or because the guard was deactivated) or to
expired (30 days idle), and never comes back to active.

## Trust boundary

The cookie is a bearer credential for one guard at one site, for patrol and SOS routes only. It never reaches
JavaScript (`HttpOnly`), never leaves the origin (`__Host-`, `Secure`), and is checked against the database on every
request. A thief with an unlocked, paired phone still needs the guard's PIN to open the app; without it, they can
only send an SOS. The guard's own bcrypt hash on the phone has the same offline brute-force trade-off as D-001,
limited to one guard.

## Risks

- **Storage eviction** on a full phone can drop the outbox if `persist()` was refused; the PWA shows a warning when
  unsent items are older than 1 hour.
- **Backdated records from a revoked phone** are possible within the grace rule above. Checkpoint QR codes are
  time-bound and signed (D-072), and such records are flagged.
- **Offline-unlocked records are flagged `guard_unverified`**, the same as on tablets; supervisors see the badge.
