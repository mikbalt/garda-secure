---
status: Accepted
date: 2026-12-23
supersedes: []
superseded_by: []
amends: [D-196, D-200]
amended_by: []
---
# D-201 - Guard phone offline-first as built: outbox, offline PIN, service worker, install prompt, WASM QR, damaged-QR photo
- **Status.** Accepted (2026-12-23, TAQ-163). Builds the D-196 parts that D-200 left out ("Offline first", "Install
  prompt", the offline PIN, "Revoked mid-shift" for queued records), on top of TAQ-158. The phone stays patrol + SOS.
- **Context.** D-200 shipped the phone online-only: every action was a direct request, and `/device/roster` and
  `/media` refused a phone.
- **Decision.**
  - **Outbox (`web/src/jaga/outbox.ts`, IndexedDB `garda-jaga`).** Start patrol, scan, the damaged-QR scan and its
    photo, end patrol and SOS are queued with client UUIDs (D-006) and sent SOS first, then oldest first. Sending runs
    on open, on `online`, every 30 s and on Background Sync (the service worker runs the same flush; a Web Lock keeps
    page and worker from sending at once). A request times out after 20 s. Offline, 5xx, 429 and 401 `unauthorized`
    stop the run and back off 5 s doubling to 5 min (429 honours `Retry-After`). 403 `guard_token_invalid` drops the
    token and resends at once, as the tablet does. Any other refusal is dropped and counted, never retried. The
    server's insert-or-get on the client id (D-157) makes resends safe. The UI updates from the queue (a scan is
    matched to the route's checkpoint locally: `SP1:`/`SP2:` carry the id, older codes the printed `qr_code`), shows
    "N data menunggu dikirim", and warns when an item is older than 1 hour. `navigator.storage.persist()` is asked.
  - **Guard token per item (amends D-200 "keeps the guard token in memory only").**
    - *What is stored.* Each outbox item in IndexedDB keeps the guard token (D-036) it was made with, or none when the
      PIN was checked offline. The in-memory token of the open app is unchanged.
    - *Why.* A queued record replays as the guard who made it, verified or `guard_unverified` exactly as when it was
      made, the same as the tablet's outbox (D-035). A token taken at replay time would mark offline-unlocked records
      as verified, or drop the verification of records made online.
    - *What bounds the risk.* The token alone authorizes nothing: every request also needs the phone's HttpOnly
      session cookie. The app opens only with the guard's PIN (D-196). The server checks the phone session on every
      request and refuses a revoked phone (401 `phone_revoked`, #293). Pairing a new phone revokes the guard's old one
      (auto-replace, one active phone per guard). The phone reaches patrol and SOS routes only.
    - *Residual risk, accepted.* Someone who has the guard's PIN and dumps the phone's IndexedDB can, after a revoke,
      still submit records whose event time is before `revoked_at` and inside D-006's 7-day window. The server accepts
      them but flags them `device_revoked_later`, so supervisors see them (D-196, "Risks").
  - **Offline PIN.** `GET /device/roster` admits a phone and returns only its own guard, with the bcrypt `pin_hash`.
    When `POST /device/guard-sessions` cannot be reached, the PWA checks the PIN with bcryptjs against that hash and
    opens without a guard token; the server flags those records `guard_unverified` (D-036). No hash yet: the PWA says
    the PIN cannot be checked offline.
  - **Service worker (`src/jaga/sw.ts`, built by `vite.sw.config.ts` to `/jaga/sw.js`, scope `/jaga/`).** It
    precaches `/jaga/`, `/config.js`, `/theme-init.js` and the assets `jaga.html` names; hashed assets (also the
    WASM, on first use) are cache-first. Today's routes and checkpoints (`GET /device/routes`) and the roster entry
    are network-first with the last good answer kept in Cache Storage. This replaces D-196's "IndexedDB with an
    ETag" for reads: the service worker already sees these requests, the answers are small, the API sends no ETag.
    `/device/shifts` and `/device/status` stay closed to the phone: it shows no shifts or hours (owner's v1 scope).
    nginx serves `location = /jaga/sw.js` (no-cache) before the `jaga.html` fallback.
  - **Install prompt.** `beforeinstallprompt` shows "Pasang di layar utama"; Samsung Internet gets two numbered steps
    ("Tambahkan halaman ke" > "Layar Utama"); nothing once installed (`display-mode: standalone`).
  - **WASM QR fallback.** Without `BarcodeDetector` the scanner loads `zxing-wasm` (reader) and its `.wasm` from our
    own `/assets/` (the package's CDN default is overridden). Compiling WASM needs `'wasm-unsafe-eval'` in
    `script-src`, now in the one SPA CSP (`web/nginx-security-headers.conf`, mirrored in `vite.config.ts`); it allows
    WebAssembly compilation only, not JS eval, and nothing from another origin.
  - **Damaged-QR photo.** "QR rusak? Foto checkpoint" picks an unscanned checkpoint and opens the camera; the photo is
    reduced on the phone to a JPEG of at most 150 KB and queued after a `method: "manual"` scan that names its key
    `sites/<site>/checkpoint/<photo id>.jpg`. `POST /media` admits a phone for `kind: checkpoint` only (other kinds
    403 `phone_not_allowed`).
  - **Revoked mid-shift.** The grace route list adds `/media`: a revoked phone may upload a photo only when a scan of
    its guard already names the key (so the photo of an accepted queued scan is not lost), otherwise 401
    `phone_revoked`. On `phone_revoked` the PWA sends what is left, clears the outbox, the cached roster and routes
    and the pairing, and shows "Semua data sudah terkirim" or "N data tidak terkirim". A new pairing for another
    guard clears the outbox first, so queued records never go out as the wrong guard.
- **Tests.** Web (`src/jaga/*.test.ts*`): outbox order (SOS first, then oldest), no loss across a reconnect, no
  double submit after a lost answer, `Retry-After`, backoff, revoked-phone grace and the refused count, stale token;
  offline PIN accept and reject against a Go bcrypt hash, and the offline unlock leaves no guard token; service
  worker scope (`/jaga/sw.js`, `/jaga/`, manifest, build, nginx) and its offline answer for routes. Integration
  (`phone_offline_test.go`): roster own guard only with a hash that accepts the PIN; offline start and scan flagged
  `guard_unverified`, replays 200 with nothing stored twice; manual scan then photo, replayed photo, selfie refused;
  revoked phone: the photo of an accepted queued scan stored, a stray photo 401, a record older than 7 days refused.
