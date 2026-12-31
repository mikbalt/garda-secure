---
status: Accepted
date: 2026-12-23
supersedes: []
superseded_by: []
amends: []
amended_by: [D-202]
---
# D-194 - One pair token for tablets and guard phones: opaque one-shot code, issuer approval, bespoke redeem endpoint
- **Status.** Accepted (2026-12-23, TAQ-157 and TAQ-158; owner answers relayed by the CEO the same day). The tablet
  side is D-195, the phone side D-196, the installer D-197. Migration: one new table here, one in D-196 (next free
  number at claim time).
- **Context.** Pairing a tablet takes about 9 steps on two devices today (D-001: a tablet account with a password,
  then a server address, a realm name, a login, an approval). The 2026-12-22 product audit names it the top blocker,
  together with self-hosting. TAQ-157 (tablet) and TAQ-158 (guard phone, PWA) both want "show a QR, scan it, done"
  and ask for one token model with two scopes: `site` (a tablet for one site) and `guard` (a phone for one guard).

## Design space

| Option | Verdict |
|---|---|
| Keycloak Device Authorization Grant (RFC 8628) | Rejected. The direction is inverted (the device shows a code and a signed-in person approves it), and the tokens it issues belong to the person who approved: the owner's own admin session would end up on a shared tablet. |
| Keycloak extension (custom grant or authenticator SPI, Java) | Rejected. It is a Java build to maintain across every Keycloak upgrade (D-052), and it would still need the API for site and guard scope. |
| Keycloak token exchange / impersonation | Rejected. Impersonation is a legacy preview feature and needs a broad privilege on the API's service account. |
| Signed JWT pair token (stateless) | Rejected. One-shot use and cancellation need a database row anyway; a JWT only adds a signing key and a longer QR. |
| Magic link to the guard by WhatsApp or SMS | Rejected. It needs the WhatsApp Business API (D-050, D-138). |
| **Opaque random code, one database row, a bespoke `POST /pair/redeem` in the API, and approval by the issuer** | **Chosen.** The API already owns site and guard scope and already creates Keycloak users (D-041). One code works for both the tablet (scanned by the app) and the phone (opened in a browser). |

## Decision

- **Code.** 10 characters of Crockford base32 (50 bits, from `crypto/rand`), shown as `ABCDE-FGHJK`. Parsing
  ignores case and dashes, and maps O to 0 and I/L to 1. The QR holds `https://<SERVER_HOST>/pair/<code>`; the
  same code is the typed fallback. The server stores only `sha256(code)`.
- **Scan window 10 minutes, one-shot, scoped.** The server sets the expiry; the scope is fixed when the code is issued.
- **The first scan binds; exactly one device wins.** Scanning is one conditional statement, the only serialization
  point. Concurrent attempts stay separate until this statement, so nothing else needs a lock:

  ```sql
  UPDATE pair_tokens SET scanned_at = now(), install_id_hash = $2, device_label = $4
   WHERE code_hash = $1 AND scope = $3
     AND scanned_at IS NULL AND cancelled_at IS NULL AND expires_at > now()
  RETURNING id;
  ```

  `scope = $3` is the client kind: `tablet` asks for `site`, `phone` asks for `guard`. A phone that opens a tablet
  QR gets `pair_wrong_device` and does not use up the code. Any other device that scans afterwards gets `pair_code_used`.
- **Setujui before any credential.** After the scan, the issuer's modal shows the scanning device ("Samsung SM-T220,
  baru saja memindai") with two buttons, **Setujui** and **Tolak**. Only the person who issued the QR
  (`created_by`) can tap them. The device shows "Menunggu persetujuan" and polls `POST /pair/redeem` with the same
  code and `install_id` every 2 s:
  - before a decision it gets 202 `{state: "awaiting_approval"}`;
  - after **Setujui** the poll issues the credential (D-195, D-196);
  - after **Tolak** it gets 403 `pair_denied`;
  - when there has been no decision for **5 minutes** after the scan, it gets 410 `pair_approval_expired`.

  A QR forwarded on WhatsApp can therefore be scanned, but it never yields a credential unless the issuer approves
  the device named on their own screen.
- **Idempotent collection.** The client sends an `install_id` (128 random bits, made once per install and kept in
  the keystore or in browser storage). If the answer carrying the credential is lost, the same code and the same
  `install_id` collect it again for up to 10 minutes after Setujui. That re-issues the credential, and the previous
  generation stops working. If the credential step fails (for example, Keycloak is down), the next poll finishes it.
- **Link previews never use up a code.** `GET /pair/<code>` only renders a page, and WhatsApp's preview crawler
  sends only GETs. A scan is a POST, sent from the app or from a button press.
- **The code is never logged.** nginx turns `access_log` off for `location ^~ /pair/`; the API logs the token id,
  never the code. Audit entries: `pair_issued`, `pair_scanned`, `pair_approved`, `pair_denied`, `pair_cancelled`
  (token id, scope, actor, device label).
- **Rate limits.** `POST /pair/redeem` has an nginx `limit_req` zone (20/min per IP, burst 10; polling counts
  toward it) and the API limiter. 20 unknown codes from one IP within 10 minutes give 429 for 10 minutes. 50 bits
  cannot be guessed inside a 10-minute window.

## Data model

```sql
CREATE TABLE pair_tokens (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  code_hash       BYTEA NOT NULL UNIQUE,
  keycloak_realm  TEXT  NOT NULL,
  scope           TEXT  NOT NULL CHECK (scope IN ('site', 'guard')),
  site_id         UUID  NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
  guard_id        UUID  REFERENCES guards(id) ON DELETE CASCADE,
  created_by      TEXT  NOT NULL,                     -- the only subject that may approve or deny
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  expires_at      TIMESTAMPTZ NOT NULL,               -- scan window, created_at + 10 min
  cancelled_at    TIMESTAMPTZ,
  scanned_at      TIMESTAMPTZ,
  install_id_hash BYTEA,
  device_label    TEXT,
  approved_at     TIMESTAMPTZ,
  denied_at       TIMESTAMPTZ,
  device_id       UUID REFERENCES devices(id),        -- set for scope site on first collection (D-195)
  guard_phone_id  UUID,                               -- FK added with guard_phones (D-196)
  CHECK ((scope = 'guard') = (guard_id IS NOT NULL)),
  CHECK ((scanned_at IS NULL) = (install_id_hash IS NULL)),
  CHECK ((scanned_at IS NULL) = (device_label IS NULL)),
  CHECK (scanned_at IS NULL OR cancelled_at IS NULL),
  CHECK (approved_at IS NULL OR denied_at IS NULL),
  CHECK ((approved_at IS NULL AND denied_at IS NULL) OR scanned_at IS NOT NULL),
  CHECK ((device_id IS NULL AND guard_phone_id IS NULL) OR approved_at IS NOT NULL),
  CHECK (scope = 'site'  OR device_id IS NULL),
  CHECK (scope = 'guard' OR guard_phone_id IS NULL)
);
```

Approve and deny are conditional updates as well (`... WHERE id = $1 AND created_by = $2 AND scanned_at IS NOT NULL
AND approved_at IS NULL AND denied_at IS NULL AND scanned_at > now() - interval '5 minutes'`). The time-based states
are not stored: "expired" means an open token with `expires_at <= now()`, and "approval expired" means a scanned
token with no decision 5 minutes after `scanned_at`. A daily scheduler job (`securepatrol worker`) deletes rows
older than 7 days.

## Types (illegal states unrepresentable)

```go
package pairing // backend/internal/pairing

type Code struct{ raw string }             // String, GoString, MarshalJSON and zerolog all print "[redacted]"
func ParseCode(s string) (Code, error)     // normalise, 10 chars, alphabet check
func (c Code) URL(host string) string      // the only way out, for the QR

type InstallID struct{ raw [16]byte }      // redacted the same way

type Scope interface{ isScope() }          // sealed: exactly one of
type SiteScope struct{ Realm string; SiteID uuid.UUID }
type GuardScope struct{ Realm string; SiteID, GuardID uuid.UUID }

type State interface{ isState() }          // stored state; the time-based ones come from Token.StateAt(now)
type Open struct{}
type Cancelled struct{ At time.Time }
type Scanned struct{ At time.Time; Label string }           // awaiting Setujui; holds no credential
type Denied struct{ Scanned Scanned; At time.Time }
type Approved struct{ Scanned Scanned; At time.Time; Device DeviceRef } // Device is nil until first collection
type Expired struct{}                      // derived: open past expires_at
type ApprovalExpired struct{ Scanned Scanned } // derived: scanned, no decision within 5 min

type DeviceRef interface{ isDeviceRef() }  // TabletRef{DeviceID} | PhoneRef{PhoneID}

type RedeemResult interface{ isRedeemResult() } // what a scan or poll hands back
type AwaitingApproval struct{}
type TabletEnrollment struct{ DeviceID uuid.UUID; Realm string; SiteID uuid.UUID; OfflineToken secret.Value }
type PhoneEnrollment  struct{ PhoneID, GuardID, SiteID uuid.UUID; Cookie secret.Value }

func (s *Service) Issue(ctx context.Context, by Actor, scope Scope) (Token, Code, error)
func (s *Service) Redeem(ctx context.Context, code Code, id InstallID, client ClientKind, label string) (RedeemResult, error)
func (s *Service) Approve(ctx context.Context, by Actor, tokenID uuid.UUID) error
func (s *Service) Deny(ctx context.Context, by Actor, tokenID uuid.UUID) error
func (s *Service) Cancel(ctx context.Context, by Actor, tokenID uuid.UUID) error
```

Only `Approved` can lead to an enrollment, and only `Redeem` with the bound `InstallID` returns one. `secret.Value`
is a new 15-line type (`backend/internal/secret`) whose only way out is `Reveal()`; the handler calls it when it
writes the response body or the cookie. On the web, `PairStatus` and the redeem response are TypeScript unions on
`state` and `kind`; in Flutter, `sealed class PairOutcome`.

## API

| Route | Who | Does |
|---|---|---|
| `POST /pair-tokens` `{scope:"site", site_id}` or `{scope:"guard", site_id, guard_id}` | admin, supervisor (`h.siteFor`; the guard must work at the site) | 201 `{id, code, url, expires_at}`. The code is shown once, in this response only. |
| `GET /pair-tokens/:id` | the issuer | `{state: "open"\|"expired"\|"cancelled"\|"scanned"\|"approval_expired"\|"denied"\|"approved", device_label?, device?: {kind, id}}`; the modal polls it every 2 s |
| `POST /pair-tokens/:id/approve` | the issuer only | Setujui; 409 `pair_not_scanned` or `pair_decided`, 410 `pair_approval_expired` |
| `POST /pair-tokens/:id/deny` | the issuer only | Tolak; same errors |
| `DELETE /pair-tokens/:id` | the issuer | cancels an open token when the modal closes; 409 once scanned (deny instead) |
| `POST /pair/redeem` `{code, install_id, client:"tablet"\|"phone", label}` | no token; rate limited | 202 `awaiting_approval`; 200 with a body per `kind` once approved (D-195, D-196); 404 `pair_code_invalid`, 410 `pair_code_expired`, 409 `pair_code_used`, 409 `pair_wrong_device`, 403 `pair_denied`, 410 `pair_approval_expired` |

`/pair/redeem` is the only `/api/v1` route that takes neither a Keycloak token nor the phone cookie (D-196). It gets
its own `location` in nginx (rate limit, no access log). Every new error `code` gets its Indonesian and English text
in `web/src/i18n/errors.ts` and in the tablet app.

## Lifecycle (checked with TLC)

Spec: [PairToken.tla](../models/pairing/PairToken.tla). It models one token, the device the issuer hands it to, a
WhatsApp copy, the approval window, a lost answer collected again, and the guard's previous phone. TLC: 280
states, and all rules hold:
- only the device that scanned first ever receives a credential (exactly one redeemer);
- **no credential is issued without Setujui**;
- a QR is never scanned at or after its expiry;
- Setujui counts only within its 5-minute window;
- at most one phone per guard is active;
- a revoked credential never comes back;
- a scanned QR never reopens, and a denied, cancelled or expired QR stays dead.

The chart hides clock ticks that change nothing, and the repeated collection of a lost answer (it stays in
"login on its way").

```mermaid
stateDiagram-v2
  s0: QR on screen
  s1: Waiting for Setujui (WhatsApp copy)
  s2: Waiting for Setujui (right device)
  s3: QR closed by issuer
  s4: Approved (WhatsApp copy), login on its way
  s5: Approved (right device), login on its way
  s6: Rejected by issuer (Tolak)
  s7: No Setujui in time
  s8: QR expired (10 min)
  s9: Paired (WhatsApp copy)
  s10: Paired (right device)
  s11: Revoked (WhatsApp copy)
  s12: Revoked (right device)
  [*] --> s0
  s0 --> s1: the WhatsApp copy scans first
  s0 --> s2: the right device scans first
  s0 --> s3: issuer closes the QR
  s0 --> s8: 10 minutes pass
  s1 --> s4: issuer taps Setujui [within 5 min]
  s1 --> s6: issuer taps Tolak
  s1 --> s7: 5 minutes pass without Setujui
  s2 --> s5: issuer taps Setujui [within 5 min]
  s2 --> s6: issuer taps Tolak
  s2 --> s7: 5 minutes pass without Setujui
  s4 --> s9: the login arrives
  s4 --> s11: issuer revokes the device
  s5 --> s10: the login arrives
  s5 --> s12: issuer revokes the device
  s9 --> s11: issuer revokes the device
  s10 --> s12: issuer revokes the device
```

The "WhatsApp copy" paths after Setujui remain only for an issuer who approves a device they do not recognise. Revoking
it is then one tap. The model does not cover clock skew between API replicas (there is one API), Keycloak being down
during collection (the next poll covers it), or a stolen device that already holds a credential (that is revocation,
D-195 and D-196).

## Trust boundary

The QR is a bearer secret for 10 minutes, and a scan alone yields nothing: the issuer must approve the device that
scanned. Whoever is approved gets a credential scoped to one site (tablet) or one guard (phone), never a staff role.
The issuer must hold admin or supervisor in the realm that owns the site; no platform-admin is involved (in v1 the
vendor keeps platform-admin, and the owner has no platform-admin seat). The redeem endpoint is public, so all of
its input is untrusted: the code format, the `install_id` length (16 bytes) and the `label` (at most 60 printable
characters, always shown escaped).

## Risks

- **An issuer who approves without reading** the device label can still approve a forwarded copy. The label and
  "baru saja memindai" make it visible, and the device list allows revoking it in one tap.
- **The code stays in browser history.** The phone browser keeps `/pair/<code>` in its history; the code is dead
  after its first scan or after 10 minutes.
