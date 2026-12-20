# GARDA backend

Go 1.26 + Fiber v2. Conventions (layers, auth, tenancy, time, errors) are in
[../CLAUDE.md](../CLAUDE.md#backend-conventions); the HTTP contract is
[../docs/api.md](../docs/api.md).

## Binaries (`cmd/`)

| Binary | Purpose |
|---|---|
| `securepatrol` | The REST API (`/api/v1`). `securepatrol worker` runs the notification worker and scheduler; `securepatrol vapid-keys` prints a Web Push key pair. |
| `signer` | Chain-head signer with its own process, key and database role (`signer run`, `keygen`, `rotate`, `verify`, `export`, …; D-071). |
| `garda-host-agent` | Host-side updater daemon outside Docker that will carry out the `/system/update/*` requests the API drops in its request directory (D-118). Still a skeleton: it watches the directory and serves `/healthz`, but plan and apply return "not implemented". |
| `garda-verify` | Offline checker for a chain export bundle: no database, network or account needed (D-073). |
| `apigen` | Writes the client types from the Go wire types; see [Contracts](#contracts). Dev tool, not deployed. |

### Getting `garda-verify`

The binary is not kept in the repo (TAQ-73). CI builds it for `darwin/arm64`, `linux/amd64` and
`linux/arm64` on every push to `init`: open the newest green run of
[CI — garda-verify](https://github.com/mikbalt/garda-secure/actions/workflows/ci-garda-verify.yml)
and download the `garda-verify-<os>-<arch>` artifact. For another target, build it yourself:
`CGO_ENABLED=0 GOOS=<os> GOARCH=<arch> go build -trimpath -o garda-verify ./cmd/garda-verify`.

## Run the API locally

The API runs on your machine with `go run`; Postgres, Redis, MinIO and Keycloak
run in Docker. You need Go 1.26, Docker with the `docker compose` v2 plugin
(the Makefile calls `docker compose`; the old `docker-compose` v1 is not
supported), `make`, `sh`, `openssl` and `jq`.

1. **Infra and Keycloak.** Follow the *Local development* paragraph of
   [Local stack](#local-stack) below: `make env`, two edits in
   `infra/.env`, `make up-infra`, `make keycloak-config`. The realms in
   `infra/keycloak/realms/` (`securepatrol-client1`, `securepatrol-client2`) are
   imported on Keycloak's first start. `make keycloak-config` also writes
   `infra/secrets/keycloak-admin-clients`, which the API needs for user management.
2. **Backend env.** Copy `.env.example` to `.env` and replace the `change_me_*`
   values with the generated ones from `infra/.env` (`APP_DB_PASSWORD`,
   `REDIS_PASSWORD`, `MINIO_APP_SECRET_KEY`). The binary reads plain environment
   variables and does not load `.env` itself.
3. **Migrations** run automatically when the API starts (`MIGRATIONS_PATH=./migrations`,
   so start it from `backend/`). The worker never runs them.
4. **Run** the API (`:8080`) and, in a second shell, the worker if you need
   notifications or scheduled jobs.

**WSL / Linux (bash)**, from `backend/`:

```bash
cp .env.example .env   # then edit the change_me_* values
set -a; . ./.env; set +a
go run ./cmd/securepatrol          # API
go run ./cmd/securepatrol worker   # worker, in another shell (load .env there too)
```

**Native Windows (PowerShell)**, from `backend\`. Run the `infra/` make steps
from WSL or Git Bash (Git for Windows ships `sh` and `openssl`; `make` and `jq`
must be installed separately); Docker Desktop serves both.

```powershell
Copy-Item .env.example .env   # then edit the change_me_* values
Get-Content .env | Where-Object { $_ -match '^[A-Z0-9_]+=' } | ForEach-Object {
  $k, $v = $_ -split '=', 2; Set-Item "env:$k" $v
}
go run ./cmd/securepatrol          # API
go run ./cmd/securepatrol worker   # worker, in another shell (load .env there too)
```

Check it is up: `curl http://localhost:8080/ready` answers `{"status":"ready",...}`.

## Local stack

From `infra/` (moved from the operations runbook, TAQ-117):

Local development (no TLS, Keycloak on :8081): `make env SERVER_HOST=localhost`,
set `KEYCLOAK_PUBLIC_URL=http://localhost:8081/auth` and `KEYCLOAK_DEV_REDIRECTS=true`
in `.env`, then `make up-infra` and `make keycloak-config` (allows the Vite dev server
`http://localhost:5173` as redirect URI). Never set `KEYCLOAK_DEV_REDIRECTS` on a server.

The **full** stack on one machine (`make up`) also works with `SERVER_HOST=localhost`, but
`make preflight` refuses that name unless you run `PREFLIGHT_ALLOW_LOCALHOST=1 make up`
(tablets and other PCs cannot reach `localhost`). On macOS Docker Desktop add
`docker-compose.local.yml` to `COMPOSE_FILE` (no `/` bind mount for node-exporter, MinIO S3
on :9002) and point `OFFSITE_BACKUP_REPO` at an existing local directory.

## Test users (manual)

There is no seed script. Create the users by hand in the Keycloak admin console
([docs/ops/keycloak.md](../docs/ops/keycloak.md) has the
production version):

1. Open `http://localhost:8081/auth/admin/`.
2. Sign in with `KC_BOOTSTRAP_ADMIN_USERNAME` / `KC_BOOTSTRAP_ADMIN_PASSWORD` from `infra/.env`.
3. Switch to the realm `securepatrol-client1`.
4. *Users → Add user*, one per role below; under *Credentials* set a password
   (turn *Temporary* off to skip the change-password step).
5. *Role mapping → Assign role* → the realm role. Every web role needs OTP, so the
   first sign-in in the web app asks you to enrol an authenticator app.

| Realm role | What that user lets you test |
|---|---|
| `admin` | Operations manager: sites, schedules, guards, devices, reports and system settings, plus user and tablet-account management. |
| `supervisor` | Shift supervisor: team status, SOS, incidents and attendance review. |
| `hr` | HR / payroll: attendance and the monthly recap, read-only. |
| `client-readonly` | Client / site owner: read-only reports and live patrol status. |
| `platform-admin` | Install-wide operator: notification channels, backups, ops alerts and `/system/status`. The `/system/update/*` routes also need the realm in `PLATFORM_ADMIN_REALMS` and an OTP sign-in in the last 10 minutes. |

Guards (officers) are not Keycloak users: an `admin` creates them in the web app
(*Guards*) and they unlock a tablet with a PIN. Tablets sign in with `device`
accounts that an `admin` creates in the web app (*Tablet accounts*). A user without a `sites`
attribute sees every site of the realm (D-042).

## Signer internals

Code-level notes on the signer (operator procedures: [docs/ops/signer.md](../docs/ops/signer.md); moved from the runbook, TAQ-117):

* **Verify.** `repository.VerifyChain(site, pins, opts)` = chain break check + signature check
  (`pins` = fingerprints held by the client; none = trust the first key).
* **Upgrade path.** A TPM/HSM-sealed key can replace the file behind `LoadKeyFile` without
  changing the data model.

## Test

```bash
go build ./... && go vet ./... && go test ./...
go test -tags integration ./...   # embedded Postgres 16, no Docker needed
```

Lint and security scans (`golangci-lint`, `gosec`, `govulncheck`) are listed in
[../CLAUDE.md](../CLAUDE.md#build--test).

## Contracts

`cmd/apigen` reads Go types through `reflect` and writes the client side of the
JSON contract: `mobile/lib/shared/models/wire.g.dart` (the bodies the tablet sends,
listed in `internal/wire.Tablet`) and `web/src/types/generated.ts` (the types the web
reads, listed in `webRoots` in `cmd/apigen/main.go`). Both files are checked in; never
edit them by hand. CI runs `go run ./cmd/apigen -check`, which fails when either file
differs from what apigen would write. apigen refuses `any`, custom JSON or text marshalling
(`MarshalText`, e.g. `netip.Addr`; `time.Time` is allowed), non-string map keys, `,string`
and two types with the same name.

To add a tablet body:

1. Declare it as a named struct in `internal/wire` and switch the handler to it
   (`var b wire.FooBody`), keeping the handler's validation.
2. Add `FooBody{}` to `wire.Tablet`.
3. Add a full and a minimal sample to `samples` in `internal/wire/golden_test.go`
   (synthetic values only) and write the goldens:
   `go test ./internal/wire -run TestGoldenContracts -update`.
4. Run `go run ./cmd/apigen` and use `FooBody(...).toJson()` at the tablet call site.

`TestGoldenContracts` pins the Go encoding in `testdata/api_contracts/` at the repo root;
`mobile/test/api_contract_test.dart` checks each golden round-trips through the generated
Dart class. A web type is one line in `webRoots` plus `go run ./cmd/apigen`, re-exported by
name from `web/src/types/index.ts`.
