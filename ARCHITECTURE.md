# Architecture

One page to orient a new developer. The reasons behind each choice are in
[docs/decisions/](docs/decisions/README.md); the HTTP contract is [docs/api.md](docs/api.md).

## Parts

| Part | Stack | Role |
|---|---|---|
| `backend/` | Go 1.26 + Fiber v2 | Four binaries, see below |
| `web/` | React 19 + Vite 8 + Tailwind 4 + TanStack Query | Dashboard for admin, supervisor, HR and client users; talks only to the API |
| `mobile/` | Flutter 3.50 (Dart >=3.14) | Shared post tablet for guards; talks only to the API, keeps an offline outbox |
| `infra/` | Docker Compose | nginx 1.30 (TLS, CSP), PostgreSQL 16.16, Keycloak 26.8, Redis 8.6.10, Silo (S3-compatible MinIO fork), Prometheus + Grafana |

Backend binaries (`backend/cmd/`, details in [backend/README.md](backend/README.md)):

| Binary | Runs as | Does |
|---|---|---|
| `securepatrol` | `api` container | The REST API under `/api/v1` |
| `securepatrol worker` | `notification-worker` container | Delivers queued notifications (email, WhatsApp, Web Push, FCM) and runs the scheduler (SLA alerts, absent flags, monthly recap, backups) |
| `signer` | `signer` container, own key and database role | Signs the head of each site's hash chain on an interval (D-071) |
| `garda-host-agent` | systemd on the host, outside Docker | Will apply updates requested from *Settings > System status* (D-114, D-118). Still a skeleton: plan and apply return "not implemented" |
| `garda-verify` | Anyone's PC, offline | Checks a chain export bundle without database, network or account (D-073) |

Tablet push goes through Firebase Cloud Messaging: the server reads its key from
`FCM_CREDENTIALS_FILE` (a compose secret; setup in [docs/ops/notifications.md](docs/ops/notifications.md#enabling-push-fcm),
*Enabling push (FCM)*); browsers get Web Push (VAPID).

## Tenancy and roles

- One Keycloak realm per client. The repo ships `securepatrol-client1` and
  `securepatrol-client2` (`infra/keycloak/realms/`); `infra/keycloak/new-realm.sh`
  adds more. Every site belongs to one realm, and the API checks the caller's
  realm owns the site on every request.
- Web roles: `admin`, `supervisor`, `hr`, `client-readonly` (the client's site
  owner), and `platform-admin` for the operator. Each tablet is a Keycloak account
  with role `device`.
- Guards are not Keycloak users. They unlock the shared tablet with a PIN, and the
  tablet sends the acting guard in `X-Guard-ID`, which the API checks against the
  tablet's site (D-001).

## A checkpoint scan, end to end

```mermaid
flowchart LR
  G[Guard scans checkpoint] --> T[Tablet app<br/>offline outbox]
  T -->|HTTPS, device token + X-Guard-ID| N[nginx]
  N --> A[API securepatrol]
  A -->|one transaction| DB[(PostgreSQL<br/>record + record_chain)]
  A -->|staff actions| AU[(audit_log<br/>append-only)]
  A -->|events| Q[notification outbox]
  Q --> W[worker] -->|email, WhatsApp,<br/>Web Push, FCM| S[Supervisor / client]
  SG[signer] -->|signs chain heads| DB
  DB -->|chain export| V[garda-verify]
```

1. The tablet queues the scan and posts it when online, with a client `id` so a
   retry is idempotent.
2. The API checks the device, the guard and the site, writes the scan and appends
   it to the site's hash chain in the same transaction.
3. Alerts (a missed checkpoint, an SOS) go into the notification outbox; the
   worker delivers them. Request handlers never call SMTP or WhatsApp directly.
4. The signer signs each chain head on its interval. An export carries the chain
   and the signed heads, so `garda-verify` can prove nothing changed afterwards.
