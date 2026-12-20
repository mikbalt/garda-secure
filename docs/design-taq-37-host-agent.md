# TAQ-37 Part 2 + TAQ-70 — Host-agent update, signed releases, private images, reversible migrations

> Committed by TAQ-114 from the Architect's design note of 2026-12-09, which the code and
> DECISIONS.md cite as "design 2.1.x" / "§2.1.x" (D-114 to D-120, `backend/cmd/garda-host-agent`,
> `infra/systemd/garda-host-agent.service`). The text below is that note as written, before the
> builds; where it and a later DECISIONS.md entry disagree, the entry wins. Draft numbers
> "D-TBD(113)".."D-TBD(116)" in section 3 are not the final entry numbers.

Status: **design draft** for Architect/owner. Nothing in the repo changes here.

Owner locks recorded on item 15 Needs-you (2026-12-09):
- **A = 2** — web-triggered update via a host-agent architecture (weeks-of-work path, chosen against the design-recommended A = 0 in `docs/design-taq-37-update-restore.md:76`).
- **B = No** — no restore button in the web UI, ever.
- **C = Private** — installed hosts pull release images from private GHCR using a long-lived registry token stored in `infra/.env`.
- **D = Yes** — `/health` already reports a real `APP_VERSION`; worker **skipjack** is landing that change on `agent/mikbalt/taq-37-dhealth-and-decisions`; **do not redesign it here**.

This note subsumes TAQ-70 (private image visibility + signing + release register) into TAQ-37 Part 2.

---

## 1. Audit of current state

### 1.1 Release pipeline and image push

- **CD workflow** `.github/workflows/cd-deploy.yml:1`:
  - Triggered by `push: tags: v*` or `workflow_dispatch` with an existing tag (`cd-deploy.yml:13-21`).
  - `verify` job (L37-87): regex-checks `v[0-9]+.[0-9]+.[0-9]+(-...)?`, confirms the tag commit is an ancestor of `init`, then waits for required workflows to be green on that commit (`REQUIRED_WORKFLOWS` L33).
  - `build` job (L89-164): pushes three images to `ghcr.io/<owner>/securepatrol/{api,web,backup-offsite}:${VERSION}` via `docker/build-push-action` (L117, L129, L141) with `provenance: mode=max` and `sbom: true` on every image. Trivy image scan (CRITICAL, fixable only) gates api+web (L151, L158).
  - `deploy` job (L166-253): `environment: production` with required reviewers, SSH to `DEPLOY_HOST` using `DEPLOY_HOST_FINGERPRINT`, exports `GHCR_TOKEN` (the short-lived `GITHUB_TOKEN`, `packages:read`) + three image digests, then runs `sh infra/scripts/deploy.sh "${VERSION}"`.
- **Host deploy** `infra/scripts/deploy.sh:1`:
  - Verifies tag==HEAD, clean work tree, preflight (L23-31).
  - Logs in to the registry **only when** `GHCR_TOKEN` is set, with `GHCR_USER` defaulting to `github-actions` (L44-48) — i.e. a server triggered outside CD has no credentials at all.
  - `compose pull --quiet`, then **optional** digest verify (`verify_digest` L53-62; only runs when `API_DIGEST`/`WEB_DIGEST`/`OFFSITE_DIGEST` are passed — the CD run passes them, a manual run on the host does not; `cd-deploy.yml:191-193` → `envs: ... API_DIGEST,...` line 203).
  - Pre-deploy DB dump (L64-67), signer-key ensure (L69-70), `compose up -d --wait --wait-timeout 600`.
  - On failure prints manual rollback steps; **does not** run `down.sql` itself (L76-85).
  - Keeps last 3 image tags (L107-115).
- **No release yet.** `docs/design-taq-37-update-restore.md:22` says the initial installer builds `VERSION=dev` and `deploy.sh` refuses it. GHCR packages have never been published.
- **No code signing** (cosign / GPG). `provenance=max` and `sbom=true` produce SLSA provenance + SBOM **attestations** written beside the image (OCI referrers), but the image itself is not signed with a vendor-owned key and the server never verifies anything beyond an optionally-supplied digest. `grep -c cosign .github/workflows/*.yml` = 0.
- **`install.sh`** at the repo root (D-096, `install.sh:1-15`): first-time install only. On second run it never updates the source tree (`install.sh:232-248`), refuses `--ref` mismatches, dumps the DBs before anything, and keeps every secret. **Not an update path.** `backup-db.sh install-rerun` sets are never rotated out (D-096).

### 1.2 `/health` endpoint and admin status page (D-099)

- `backend/cmd/securepatrol/main.go:207` wires `app.Get("/health", handler.Health(pool, rdb))`.
- `backend/internal/handler/health.go:14` currently has `const version = "1.0.0"` — hard-coded, **not** the running image tag. Skipjack on `agent/mikbalt/taq-37-dhealth-and-decisions` is replacing this with `h.Cfg.AppVersion` (lock D). `/health` already returns `{status,db,redis,version}`. **Do not redesign.**
- `GET /system/status` (`backend/internal/handler/system.go:13`) is the D-099 operator view: running image tag (from `APP_VERSION`), newest release tag (`h.updates.Latest()` against GitHub, cached 6h, 10m after a failure — `cd-deploy` note on `UPDATE_CHECK_URL`), DB backup summary, off-site status file. **Platform-admin only** (D-099, `PLATFORM_ADMIN_REALMS`). It is read-only.
- Image tag is read from env `APP_VERSION` which is set by compose to `${VERSION:-dev}` (`infra/docker-compose.app.yml:141`).

### 1.3 Migrations — up/down pair coverage

Audited 5 recent migrations:
- `017_client_orgs.up.sql` + `017_client_orgs.down.sql` — down is lossy (`DROP TABLE client_orgs`, `017_client_orgs.down.sql:1-5`), header says "Only the grouping of sites under client companies is lost. Read docs/ops/releases.md first".
- `018_sla_targets.{up,down}.sql` — both present.
- `019_shift_no_overlap.{up,down}.sql` — both present.
- `020_guard_sites.{up,down}.sql` — both present.
- `021_guard_deactivated_at.{up,down}.sql` — down is non-lossy aside from the `deactivated_at` timestamps (`021_guard_deactivated_at.down.sql:1-4`).

**Convention is already honoured** — every pushed migration ships a `.down.sql`. The contract is not yet machine-checked, though:
- `ci-backend.yml:72-73` runs integration tests against embedded Postgres 16 (`go test -tags integration -count=1 ./internal/integration/`) but no step iterates `up → down → up` for each migration pair.
- docs/ops/releases.md (per `017_client_orgs.down.sql:2`) already prescribes "run the down script and set `schema_migrations.version`" for rollbacks across a migration (also in D-097 tail paragraph).
- `scripts/deploy.sh:76-84` prints the rollback runbook on failure but does not execute down.sql.

### 1.4 Existing privileged helpers

- There is **no** host-side agent today. Every privileged action on the server is a human shell session.
- The containers run read-only, cap-drop ALL, no-new-privileges (`docker-compose.app.yml:16-23` `x-app-hardening`); none has the Docker socket mounted. (`docker-compose.yml`, `docker-compose.app.yml`, confirmed.)
- Signer is the only service with a dedicated user and private key on a dedicated volume (`docker-compose.app.yml:209-235`, `scripts/signer-key.sh`). That design — one container reads one secret file off a volume no one else mounts — is the existing analogue of the host-agent's token-reading surface.

### 1.5 Release docs

- `docs/design-taq-37-update-restore.md` already exists (v `a07317b`) and recommends **option 0** (CLI+CD stays). Owner is now overriding to **option 2**.
- `docs/ops/releases.md` is the manual update + rollback runbook; `docs/ops/backups.md` is the restore drill.
- `docs/release-notes.md` exists (D-108 requires it per release).

---

## 2. Proposed architecture per subsystem

### 2.1 Host-agent (A = 2 locked)

**Redesign from first principles** (`pstack:principle-redesign-from-first-principles`): A = 2 is a new privileged subsystem that must not graft onto the exposed API container. Two separate components move:

- `garda-host-agent` — a small single-binary Go program that runs **as a dedicated system user on the Ubuntu host**, under systemd, outside Docker. Its only file I/O is `/opt/securepatrol/infra/.env`, `/opt/securepatrol/update/{request,result,history}.json` on a dedicated host directory (0750, agent-owned), and a socket on `/run/garda-host-agent.sock` (0660, agent user + `docker` group — see §2.1 trust boundary). It shells `docker compose` and `git` with a hardcoded workdir of `/opt/securepatrol`.
- `garda-update-broker` — a short middleware on the API side. One Fiber handler per verb (`POST /system/update/plan`, `POST /system/update/apply`, `GET /system/update/status`). It **does not talk to Docker**. It writes a request file in a bind-mounted directory the agent reads, and reads back status.

#### 2.1.1 Delivery shape — exhaust the design space

| | Approach | Pros | Cons | Verdict |
|---|---|---|---|---|
| 1 | **Sidecar container in compose** mounting `/var/run/docker.sock` or `tcp://2375` | zero host install | socket in a container = row 3 of the existing option table (`docs/design-taq-37-update-restore.md:38` "rejected: an API bug becomes host takeover"). Even in a separate container, the socket is Docker's own universal root and the API+web share its network. Same objection in D-099 setup. | **No** |
| 2 | **systemd service on the host** (`garda-host-agent.service`), binary in `/usr/local/bin/garda-host-agent`, runs as a dedicated `garda-host-agent` user in the `docker` group | auditable, lifecycle well understood, survives compose churn, logs via journald, update-the-agent story matches Docker/other host packages, minimum privilege is explicit in the unit file | needs a one-time host install (adds a step to `install.sh` and an upgrade story for the agent itself), tied to Ubuntu for now | **Yes** |
| 3 | **exec-in-container** (API runs `docker exec` into a privileged helper on the host) | reuses one process tree | requires a listener on the host that is at least as privileged as option 2, with none of the auditability. Undefendable. | **No** |

**Pick: option 2 (systemd service on the host).** It matches the installer's audience (Ubuntu 24.04, bare-VM / one-box), the auditable surface the owner is already used to for Docker itself, and keeps the whole update process observable via `journalctl -u garda-host-agent`. The installer gains one `install_host_agent` step (fetches the pinned agent binary + signature from GHCR releases, verifies, installs the unit, enables it).

Only Ubuntu 24.04 x86_64/arm64 is supported for the agent, matching `install.sh:102-114`. Other platforms keep the CLI path.

#### 2.1.2 Protocol web UI ↔ host-agent — exhaust

| | Shape | Verdict |
|---|---|---|
| 1 | **REST over a Unix domain socket** on `/run/garda-host-agent.sock`, mounted read-write into the API container only | **Yes** — kernel-enforced access control via file mode, no network exposure, no AuthN needed between the agent and the API |
| 2 | REST on loopback TCP (`127.0.0.1:9094`) | No — any container on the host network can hit it; the API is on a Docker bridge and would need host-networking |
| 3 | SSE for progress + REST for commands | SSE is the right UX, but a single Unix socket serves both: the agent streams progress on a hanging GET. Keep option 1 + SSE on the same socket. |
| 4 | Shared-volume state file only (no socket) | No — polling adds latency and makes cancellation + an "another admin is already updating" error hard to express cleanly |

**Pick: REST over a Unix socket, SSE for progress.** The API opens `GET /update/stream` for the UI to subscribe; `POST /update/plan` and `/apply` write the request. The web UI talks only to the API, same `/api/v1` origin, same CSP.

#### 2.1.3 AuthN sequence

1. User on `/system/status` clicks **Prepare update**.
2. Browser calls `POST /api/v1/system/update/plan` with `{target:"vX.Y.Z"}`. The API checks the JWT: must have `platform-admin` in `PLATFORM_ADMIN_REALMS` (D-032, D-099), must be a fresh sign-in **with OTP** (within the last 10 min; same bar as the restore drill's §2.5 proposal in `design-taq-37-update-restore.md:56`). Refuses with 403 while `PLATFORM_ADMIN_REALMS` is empty — matches the recommendation in `design-taq-37-update-restore.md:57`.
3. API writes a **request file** onto a bind-mounted directory `/srv/garda-agent/requests/<uuid>.json` holding only `{target, actor:"realm/username", requested_at, request_id}`. Nothing else. No shell, no path, no image repo — the agent has its own config.
4. API returns the `request_id`; UI opens an SSE on `GET /api/v1/system/update/plan/<id>/stream`.
5. The host-agent watches the directory (`inotify`); picks up the file, moves it to `in-progress/`, drops `requested_at >= now-5min` mail. **The agent ignores any field it did not expect**, so a compromised API container cannot smuggle a path.
6. The API tails `/srv/garda-agent/results/<id>.jsonl` and forwards JSON lines to the SSE.

Trust between the API container and the host-agent is file-mode plus the single-field wire. The web UI → API side carries the user authN; the API → agent side carries none, by design: the agent trusts only its config and the tag it fetches and verifies (§2.2).

#### 2.1.4 Trust boundary

- Agent runs as `garda-host-agent` system user, member of `docker` group **only**. No shell, no sudo. systemd unit sets `NoNewPrivileges=yes`, `ProtectSystem=strict`, `ProtectHome=yes`, `PrivateTmp=yes`, `CapabilityBoundingSet=` empty, `SystemCallFilter=@system-service @network-io`, `ReadWritePaths=/opt/securepatrol /srv/garda-agent /var/lib/garda-host-agent`.
- Agent **never execs arbitrary commands**: an in-process state machine (§2.1.5) only invokes `docker compose pull`, `docker compose up -d --wait`, `docker compose exec postgres pg_isready`, `cosign verify`, `git fetch`, `git checkout --detach refs/tags/<target>` and `scripts/deploy.sh` with a validated version string. Each is a `exec.Command` with fixed `argv[0]` and arg allowlist. `target` is re-validated against `^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$` before any shell call (same regex as `cd-deploy.yml:48`).
- The agent **must not read the GHCR registry token** — it's `scripts/deploy.sh`'s business via `GHCR_TOKEN` env. The agent passes `GHCR_TOKEN` through from `infra/.env` to `deploy.sh` without ever logging it (`§2.3`).

#### 2.1.5 Update state machine (type-system discipline)

Illegal states must be unrepresentable. One `UpdateRun` struct guards every transition; the file in `in-progress/` is at most one. A second request while one is in flight is refused with `409 update_in_progress`.

```mermaid
stateDiagram-v2
  [*] --> Idle
  Idle: idle (no request)
  Idle --> Planned: POST /plan {target}
  Planned: planned (tag checked, release notes fetched)
  Planned --> Idle: cancel / 30min expiry
  Planned --> Pulling: POST /apply
  Pulling: pulling (docker compose pull)
  Pulling --> Verifying: images pulled
  Pulling --> Failed_Pull: pull error
  Verifying: verifying (cosign verify, digest pin)
  Verifying --> Backing_Up: signatures ok
  Verifying --> Failed_Verify: signature mismatch
  Backing_Up: backing_up (backup-db + mark previous_version)
  Backing_Up --> Applying: dump ok
  Backing_Up --> Failed_Backup: dump error
  Applying: applying (deploy.sh up -d --wait, migrations run)
  Applying --> Applied: wait returned 0 AND /health ok AND APP_VERSION=target
  Applying --> Rolling_Back: wait failed OR /health degraded >=5min
  Rolling_Back: rolling_back (git checkout previous, down.sql if any new migration, deploy.sh previous)
  Rolling_Back --> Rolled_Back: previous up, /health ok
  Rolling_Back --> Needs_Human: rollback itself errored
  Applied --> [*]
  Rolled_Back --> [*]
  Failed_Pull --> [*]
  Failed_Verify --> [*]
  Failed_Backup --> [*]
  Needs_Human --> [*]
```

Key invariants (`pstack:principle-make-operations-idempotent`):
- **Interruption at every edge**: the run file in `in-progress/` is atomically renamed in/out; `Planned→Pulling→Verifying→Backing_Up→Applying` each write a JSON line to `results/<id>.jsonl`. On agent restart the state is re-derived by reading the last line; `Pulling`, `Verifying`, `Backing_Up` are safe to resume because `docker compose pull`, `cosign verify` and `backup-db.sh` are idempotent. `Applying` is the only non-idempotent step: if the agent crashes mid-`compose up`, the next restart runs `docker compose ps --format json`, and if images already match target, continues to Applied verification; otherwise moves to `Rolling_Back`.
- **Update lock = the single `in-progress/` file.** No Redis, no DB lock. `pstack:principle-separate-before-serializing-shared-state`: rather than coordinate two concurrent requests through shared state, the file-presence check in the agent **is** the serialisation.
- **Reversibility horizon**: `applied` keeps `previous_version` in `/srv/garda-agent/history.json`. `scripts/deploy.sh` already keeps the last 3 image tags locally (`deploy.sh:109-114`); the agent keeps 3 matching DB dumps (labelled `pre-vX.Y.Z-from-vY.Z.W`, same scheme as today `deploy.sh:66`).

#### 2.1.6 Audit

- Every transition appends to `/var/lib/garda-host-agent/journal.jsonl` **and** writes to journald (same line). Agent restarts replay the journal at `INFO`.
- API-side, the `POST /plan` and `POST /apply` calls write to the existing audit log (same table/handler as all `admin` writes) with the `platform-admin` actor; this is what pays for D-099's audit trail.
- The D-099 status page gains a read-only **Last update** card: last transition, timestamp, actor, target. The card is a plain `GET /system/status` addition populated by the API reading `/srv/garda-agent/history.json` (the file is 0640 agent:api-group).

### 2.2 Signed-tag release pipeline

#### 2.2.1 What signs

- **Cosign (sigstore)**. The CD workflow already writes OCI provenance + SBOM attestations (`cd-deploy.yml:121-150`); cosign is the natural way to also sign the image manifest and attestations. Alternatives (GPG on tags, Docker Content Trust / Notary v1) are off-ramps that neither GitHub nor Dependabot's toolchain treats as first-class in 2026.
- Pick keyless **Fulcio OIDC + Rekor** for the release signature. Reasons: no key custody (keys exist for ~10 minutes, bound to the GitHub Actions OIDC identity `repo:<owner>/garda-secure:ref:refs/tags/v*`), no "where is the key" footgun, and the Rekor transparency log is itself auditable. Keyless matches the owner's "one developer, infrequent releases" cadence.
- **Fallback (TBD-1)** if Fulcio reachability becomes a problem for installed customers: a **keyed** cosign key held offline (hardware token) and only loaded into a dedicated signing job. See §4.

#### 2.2.2 What verifies at pull

- The host-agent runs `cosign verify ghcr.io/<owner>/securepatrol/api:vX.Y.Z --certificate-identity-regexp '^https://github.com/<owner>/garda-secure/\.github/workflows/cd-deploy\.yml@refs/tags/v' --certificate-oidc-issuer 'https://token.actions.githubusercontent.com'` before `docker compose up`.
- Same call for `/web:vX.Y.Z` and `/backup-offsite:vX.Y.Z`. All three must verify.
- **Fail closed**: `Verifying` transition fails to `Failed_Verify`; no `compose up` runs. The agent never falls back to an unsigned image.
- The verify also checks the `provenance` and `sbom` attestations are **present** (not validated line-by-line, but their existence is a canary — missing attestations in a release that was built by `cd-deploy.yml` means something is wrong).

#### 2.2.3 Key distribution / root of trust

- The OIDC issuer and the certificate identity regex are **compiled into the agent binary**. There is no per-customer config file to fat-finger. A new issuer or workflow name requires a new agent release.
- Fulcio's root is the stock sigstore root that cosign ships with — standard practice.
- The agent binary itself is signed the same way (keyless cosign) and verified by the **installer** on first install, out of band:
  1. `install.sh` fetches the pinned agent binary from `https://github.com/<owner>/garda-secure/releases/download/<agent-version>/garda-host-agent-linux-<arch>` + `.sig` + `.pem`.
  2. `install.sh` runs an embedded one-shot `cosign verify-blob` (cosign is installed in the same step as docker).
  3. Only then does `install.sh` enable the systemd unit. **Bootstrap = install.sh.**

#### 2.2.4 Revocation

- A compromised keyless signature can be **rejected** at verify time by narrowing the agent's certificate-identity regex in a new agent release; the rejected signature's Rekor entry stays in the transparency log for forensics.
- There is no rotation runbook for the signing identity itself (it is ephemeral by design). The runbook step is: "publish an agent update that pins to the new workflow / repo path".
- Customers "pick up" a new root of trust by updating the agent (§2.1.1's installer upgrade step).

#### 2.2.5 Attestations

- `provenance: mode=max` and `sbom: true` stay as today (`cd-deploy.yml:121-150`). These are OCI referrers on the image manifest and are present on every release.
- A customer who wants to audit an image can run `cosign tree ghcr.io/<owner>/securepatrol/api:vX.Y.Z` and get all four (image sig, sbom, provenance, sbom attestation). The agent surfaces a 1-line summary in the D-099 "Last update" card ("image signed by `cd-deploy.yml@v1.2.3`"), nothing more.

### 2.3 Private-image registry-token model (C = Private — SUBSUMES TAQ-70)

#### 2.3.1 Token shape

Three options, with the required scope `read:packages`:

| | Shape | Pros | Cons |
|---|---|---|---|
| 1 | **Fine-grained GitHub PAT**, `read:packages` only, no repo scope | easy to create, scoped to one owner | lifetime capped at 1 year by GitHub; attached to a person (bus factor) |
| 2 | Dedicated **GHCR registry token** (`ghp_` style but user-scoped read:packages) | same lifetime story | same bus factor |
| 3 | **GitHub App installation token** generated on demand | no long-lived secret on the host; each pull mints a token via JWT | needs a per-install GitHub App installation, outbound HTTPS to `api.github.com` with each pull, and app-credential custody on the vendor side |

**Pick: option 1 (fine-grained PAT), rotated yearly, one per customer.** Reasoning follows.

#### 2.3.2 Scope

- `read:packages` on `ghcr.io/<owner>/securepatrol/*` only. No repo, no issues, no actions.
- Token is bound to a vendor service account (`garda-releases-bot`), not a person.

#### 2.3.3 Per-customer vs shared — exhaust (`pstack:principle-exhaust-the-design-space`)

- **Shared token** (one PAT for the whole fleet): one leak on any customer host = every future customer loses the token at rotation; today's images are already on their disks. Blast radius = **every unpatched customer and every prospect** who hasn't installed yet but will pull from the same token. Operational cost: one rotation a year.
- **Per-customer token**: one leak = one customer re-provisions. Blast radius = **one customer**. Operational cost: N rotations/year + a provisioning endpoint.

Today's fleet: 1 vendor, 0 real customers yet (the install path is still a demo). In 12-24 months: single-digit customers.

**Pick per-customer**, created at purchase, baked into the installer bundle the customer runs. At fleet < 50 the N rotations are manual-plus-cron; the vendor has one script that iterates `gh api` to rotate. If the fleet reaches hundreds, upgrade to option 3 (GitHub App on-demand tokens); the host-agent abstracts that behind `GHCR_TOKEN`, so the change is vendor-side only.

#### 2.3.4 Rotation

- **Cadence**: yearly, one month before PAT expiry (GitHub emails 7-day warnings — the vendor's own cron is the true driver).
- **On-breach**: `scripts/revoke-customer-token.sh <customer>` deletes the PAT at GitHub, regenerates, writes a new `.env.d/ghcr-token` to a customer-reachable drop (same channel as the owner currently delivers the `--host` arg: see `install.sh:21-25`).
- **Who rotates**: vendor owner. There is one.
- **How customers pick up a new token without a site visit**: the host-agent has a `POST /api/v1/system/update/token` endpoint behind the same platform-admin+OTP AuthN as updates. The customer pastes the new token into the web UI; the API writes it to `/srv/garda-agent/requests/token-rotate.json`; the agent writes it into `/opt/securepatrol/infra/.env` (re-setting `GHCR_TOKEN=...`), then `docker logout ghcr.io && docker login ghcr.io -u <user> --password-stdin` — same flow as `deploy.sh:44-48` already does, hoisted to a dedicated transition.
- **Token-renewal endpoint** (owner-facing, not customer-facing): the owner's CI has a monthly job that checks `expires_at` of each customer PAT and emails the owner `30 days to go`.

#### 2.3.5 Storage on installed host

- Stored in `/opt/securepatrol/infra/.env` as `GHCR_TOKEN=ghp_…`, mode 0600 (`install.sh:378-381`'s `set_env` already preserves 0600 with `cp -p`).
- The `.env` is the existing convention (`deploy.sh:44-48` reads `GHCR_TOKEN` from it in the SSH script; `install.sh` writes mode 0600; `ci-installer.yml:94` asserts `.env` is 0600). No Docker secret volume, no new storage shape.
- **Not a Docker secret**: Docker secrets on Compose are backed by the same filesystem; the `.env` is simpler and already in the audit surface of every operator. Adding a secret volume doubles the "where is this credential" story for zero new boundary.

#### 2.3.6 Bootstrap

- First install: the customer pastes the token (shipped by the owner as part of purchase, via password manager or signal) into an `install.sh --host X --ghcr-token <token>` flag; `install.sh` writes it to `.env` **and** stays idempotent on re-run (re-run with no flag keeps what is there, matching the existing "secrets are not changed" rule at `install.sh:385-389`).
- If the customer prefers not to paste at install time, the install can proceed with an empty token (installer `make up-infra` only) and the token is pasted later into the web UI (§2.3.4).

### 2.4 Per-release down-migrations

#### 2.4.1 Convention

**Lock what is already true**: every migration ships with a `*.down.sql`. Confirmed 017-021 (§1.3).

**Breaking-back-compat** case: a migration whose data is genuinely irreversible (e.g. dropping a column holding newly-captured data) still ships a down.sql. The down may be lossy; it must document the loss in a comment header. Example already in-tree at `017_client_orgs.down.sql:1-2` ("Only the grouping of sites under client companies is lost. Read docs/ops/releases.md first").

The convention header format:

```
-- <nnn>_<name>.down.sql
-- rollback: <lossy|clean>
-- loses: <columns/tables/triggers, or "nothing">
-- notes: <what docs/ops/releases.md adds, if anything>
```

A migration whose `rollback: lossy` is set triggers a DECISIONS entry pointer in the same release (see §3.4).

#### 2.4.2 CI gate — migration pair test

Add one job to `ci-backend.yml` (not touching the existing `test` job):

```yaml
  migrations:
    name: Migration pair (up → down → up)
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@...
      - uses: actions/setup-go@...
      - name: Apply all up, all down, all up again
        run: go test -tags integration -count=1 ./internal/db -run TestMigrationPair
```

The Go test uses the embedded Postgres 16 that `./internal/integration` already brings up (confirmed `ci-backend.yml:72-73`). It:
1. runs every `.up.sql` in order,
2. runs every `.down.sql` in reverse,
3. runs every `.up.sql` again,
4. asserts `schema_migrations.version` matches the top of the directory listing at each step, and
5. asserts that `pg_dump --schema-only` of the "after step 1" and "after step 3" are byte-for-byte equal (same technique D-097 uses: "a test applies 017 and its down script to signed data and compares them byte for byte").

Each `.down.sql` is required to exist; absence is a build error (ci-backend "lint" job gains one `test -f backend/migrations/<n>_*.down.sql` for each `*.up.sql`).

#### 2.4.3 Explicit no-down flag

For the honest-irreversible case (dropping a column we cannot reconstruct), a down.sql can be marked `-- rollback: lossy` and still pass the pair gate — the test tolerates the loss provided (step 3 = step 1) **modulo** the explicitly-listed lossy columns. We won't build the exception into the test itself: the migration author writes a dedicated test under `internal/db/migrations_lossy_test.go` that asserts the limited loss it claims.

A truly irreversible migration (no `.down.sql`) is **not supported**. If it is ever truly needed, a new `.no-down` sibling file (zero bytes) plus a DECISIONS entry explaining why is the override. The CI gate reads `.no-down` and skips. **Expected frequency: never.**

#### 2.4.4 Interaction with the host-agent state machine

- `Applying` runs `scripts/deploy.sh <target>`. `deploy.sh` runs migrations because the API container runs them on startup (`main.go:109-114`).
- `Rolling_Back` is split in two:
  - **No new migration in the target release**: `git checkout --detach refs/tags/<previous>` + `docker compose up -d --wait`. Images and schema match; `scripts/deploy.sh:77-78` message #1.
  - **One or more new migrations in the target release**: the agent **cannot** run the earlier release against the newer schema (older binary + newer schema = undefined). It:
    1. stops api + notification-worker (`docker compose stop api notification-worker`),
    2. applies each `<n>_*.down.sql` of migrations whose `n > schema_migrations.version` of the previous release, as the owner DB role, in reverse,
    3. sets `schema_migrations.version` to the previous target,
    4. `git checkout --detach refs/tags/<previous>`,
    5. `docker compose up -d --wait`.
  - This is exactly what `scripts/deploy.sh:77-83`'s failure message tells a human to do today; the agent encodes that runbook.
- **Refusal to roll back past an irreversible point**: if any `<n>_*.down.sql` claims `rollback: lossy` AND the lost data would include post-deploy writes, the state machine refuses to auto-rollback and transitions to `Needs_Human` with a message pointing at docs/ops/releases.md. The judgement is the agent's, not the UI's; the UI shows a loud banner.

---

## 3. DECISIONS.md draft entries

**Numbering note.** DECISIONS head at the time of this draft is **D-110** (`DECISIONS.md:1347`, TAQ-66 "A deactivation never cuts off the SOS…"). Worker **skipjack** on `agent/mikbalt/taq-37-dhealth-and-decisions` is landing a `/health APP_VERSION` decision that is likely to take D-111 (and may supersede an earlier D-099 clarification, which would consume a second number). The draft entries below are numbered **D-TBD** starting at **D-113** (two above head, as instructed); **if skipjack lands only one number, these slide down to D-112–D-115**. Update the IDs at merge time.

### D-TBD(113) — Host-agent architecture for web-triggered updates

- Date: 2026-12-09. Status: **Proposed**. Migration: none.
- **Context.** Owner lock on TAQ-37 item 15 picked option 2 of `docs/design-taq-37-update-restore.md:76` (web-triggered via host-agent) against the design-recommended option 0. The admin-only *Settings → System status* page (D-099) gains a **Prepare update** → **Apply update** flow.
- **Decision.** A new `garda-host-agent` runs as a dedicated non-root system user on the Ubuntu host under systemd, member of the `docker` group only, with `NoNewPrivileges=yes`, `ProtectSystem=strict`, empty `CapabilityBoundingSet`, an empty shell, and a hardcoded workdir of `/opt/securepatrol`. The API container and the agent speak REST over a Unix domain socket at `/run/garda-host-agent.sock` (0660), with SSE for progress. Illegal states are made unrepresentable by a single `in-progress/` file on `/srv/garda-agent/`. A second concurrent update request is refused 409. Platform-admin + a fresh OTP sign-in is required at the API before any plan or apply. State machine: `Idle → Planned → Pulling → Verifying → Backing_Up → Applying → Applied | Rolling_Back → {Rolled_Back | Needs_Human}` (see §2.1.5). Audit logs: journald + an append-only `/var/lib/garda-host-agent/journal.jsonl`, plus the API-side audit log for the human action.
- **Alternatives considered.** (a) **sidecar container with `docker.sock`**: rejected — an API bug becomes host takeover (same reason as the "option 3" row of `docs/design-taq-37-update-restore.md:38`). (b) **exec-in-container via SSH or a privileged helper**: rejected — needs a listener on the host at least as privileged as option 2 with none of its auditability.
- **Consequences.**
  - *Easier*: single operator can trigger an update from the browser without SSH; audit trail per-update; failure rollback is codified not verbal.
  - *Harder*: one more component to version and sign; the installer gains an agent-install step; the agent itself is a new privileged target and must be reviewed as such.
- **References.** `install.sh` (install path), `infra/scripts/deploy.sh:1`, `backend/internal/handler/system.go:13` (status page), `backend/internal/handler/health.go:14` (version source), `docs/design-taq-37-update-restore.md:37-39, 54-58`.
- **Related.** D-099 (status page is the entry point), D-032 (`PLATFORM_ADMIN_REALMS`), D-110 (current tail).

### D-TBD(114) — Release images: cosign keyless signatures + fail-closed verify by the host-agent

- Date: 2026-12-09. Status: **Proposed**. Migration: none.
- **Context.** TAQ-70 subsumed: installed hosts will pull images without the CD workflow's short-lived token in-session. Verification at pull time must be strong enough that a compromised registry alone does not deliver a backdoor.
- **Decision.** `cd-deploy.yml` adds a cosign sign-and-attest step for each of the three images (api, web, backup-offsite), using **keyless** GitHub Actions OIDC against Fulcio and Rekor. The host-agent runs `cosign verify` for each image against a compiled-in certificate-identity regex (`^https://github.com/<owner>/garda-secure/\.github/workflows/cd-deploy\.yml@refs/tags/v`) and OIDC issuer (`https://token.actions.githubusercontent.com`) before `docker compose up`. If any image fails to verify, the update transitions to `Failed_Verify` and never runs `up`. The existing `provenance: mode=max` and `sbom: true` attestations (`cd-deploy.yml:121-150`) stay and are checked to exist.
- **Alternatives considered.** (a) **GPG-signed git tags**: rejected — signs the commit, not the image; doesn't survive a compromised registry. (b) **Keyed cosign** (long-lived hardware-held key): kept as a documented fallback in §4 TBD-1, but default is keyless because it eliminates key-custody as a failure mode and matches the owner's cadence (one developer, infrequent releases).
- **Consequences.**
  - *Easier*: a compromised registry alone cannot push a new release; forensics are automatic via Rekor.
  - *Harder*: Fulcio and Rekor must be reachable from each customer host at update time (Rekor is CDNed, but a strict-egress site needs an allow-list added to its firewall runbook).
- **References.** `.github/workflows/cd-deploy.yml:117,129,141` (image build+push), `infra/scripts/deploy.sh:53-62` (digest verify today).
- **Related.** D-096 (installer trust), D-099 (status page), D-TBD(113) (agent executes the verify).

### D-TBD(115) — Private GHCR, per-customer long-lived registry token in `.env`

- Date: 2026-12-09. Status: **Proposed**. Migration: none.
- **Context.** Owner lock C = Private: images stay private on GHCR, each installed host logs in to pull. Supersedes the "yes (the repository already is public)" recommendation of `docs/design-taq-37-update-restore.md:81`.
- **Decision.** Each customer receives a dedicated fine-grained GitHub PAT scoped **only** to `read:packages` on `ghcr.io/<owner>/securepatrol/*`, bound to the `garda-releases-bot` service account. The token lives in `/opt/securepatrol/infra/.env` as `GHCR_TOKEN=…` (mode 0600; existing convention of `install.sh:378-381` and asserted by `ci-installer.yml:94`). Rotation is yearly (PAT lifetime cap), driven by a monthly vendor cron that emails the owner 30 days before expiry. On-breach rotation is `scripts/revoke-customer-token.sh <customer>` and a drop of the new token via the same channel the install `--host` arg already uses. Customers accept a new token through a dedicated UI flow (`POST /api/v1/system/update/token`) guarded by the same platform-admin+OTP AuthN as updates, which triggers the host-agent to rewrite `.env` and `docker login`. The current shared-fleet-wide model is **rejected** on blast-radius grounds.
- **Alternatives considered.** (a) **GitHub App on-demand installation token**: superior at scale but requires app-credential custody and per-pull outbound to `api.github.com`; revisit when fleet > ~50 customers. (b) **Shared fleet token**: rejected — one leak compromises every future pull across the fleet and every prospect.
- **Consequences.**
  - *Easier*: leak of one customer's host does not touch any other customer's ability to pull.
  - *Harder*: N rotations/year; a provisioning step added to the purchase runbook; a token-rotation UI flow needs building.
- **References.** `infra/scripts/deploy.sh:44-48` (login flow), `infra/.env` (`install.sh:378-381`), `cd-deploy.yml:195` (short-lived packages:read token today).
- **Related.** D-096 (installer), D-TBD(113) (agent holds the rotation step), D-TBD(114) (verifies the images this token pulls).

### D-TBD(116) — Every migration ships a reversible down; CI enforces up→down→up

- Date: 2026-12-09. Status: **Proposed**. Migration: none.
- **Context.** Rollback across a migration already requires a down.sql per D-097; the host-agent's `Rolling_Back` state must execute them without human intervention when the irreversible horizon permits. The convention is honoured in-tree for migrations 017-021 (verified §1.3) but not machine-checked.
- **Decision.** Every migration `<n>_*.up.sql` **must** have a sibling `<n>_*.down.sql` with a header comment of the form `-- rollback: <lossy|clean>` and `-- loses: <...>`. A new `migrations` job in `.github/workflows/ci-backend.yml` runs `up → all down (reverse) → up again` against embedded Postgres 16 (same mechanism `./internal/integration` already uses at `ci-backend.yml:72-73`) and asserts `pg_dump --schema-only` byte-for-byte equal at step 1 vs step 3, modulo columns explicitly listed as `-- loses: …`. Truly irreversible migrations (no down) require a `.no-down` empty sibling + a dedicated DECISIONS entry explaining why; the CI gate reads the `.no-down` and skips. Default expectation: **never used**.
- **Alternatives considered.** (a) **No automated gate, keep review-only**: rejected — a single missing down after the host-agent ships means a rollback at 3am is a manual script again, defeating D-TBD(113)'s rollback state. (b) **Embed rollback into each release's test pack, not CI**: too late — the pair contract is cheapest to enforce per-PR.
- **Consequences.**
  - *Easier*: automatic rollback can trust each `.down.sql`.
  - *Harder*: lossy-down migrations must label themselves, and PR authors must think about the rollback invariants at write time.
- **References.** `backend/migrations/017_client_orgs.down.sql:1-2` (existing lossy-down example), `.github/workflows/ci-backend.yml:72-73` (embedded Postgres today), `infra/scripts/deploy.sh:77-84` (the human-runbook this encodes).
- **Related.** D-097 (introduced the "run the down script" rollback rule), D-071 (why "restore pre-deploy dump" is unsafe), D-TBD(113) (consumes this gate).

---

## 4. TBDs — implementation details not resolvable from the repo alone

1. **Keyless cosign Fulcio/Rekor reachability from customer egress.** Some customer networks will blocklist arbitrary `oauth2.sigstore.dev` / `rekor.sigstore.dev` traffic. If one real customer refuses, D-TBD(114)'s fallback (keyed cosign with offline-held key) is the escape hatch; it requires a key-custody runbook that this note does not draft. **Decide after the first customer install.**
2. **Agent self-update channel.** The host-agent is itself a signed binary; whether it self-updates (`garda-host-agent --self-update`) or waits for an installer re-run is undecided. Self-update is one more privileged motion; waiting for re-run adds a customer-site step per agent release. **Default proposal: no self-update; new agent ships via a new `install.sh` re-run. Flag for owner.**
3. **"Needs_Human" alerting.** Who gets paged when the state machine lands in `Needs_Human`? The existing `ops_alert_rules` table (`backend/internal/repository` carries `ListOpsAlertRules`) is the natural channel. The exact rule shape (new `op_alert_kind='update_stuck'`, or reuse `backup_failed` wording) is not yet decided; needs an operator review.

---

## 5. Builder handoff — PR sequencing

Explicit anti-collision with the three in-flight branches:
- **nixie** owns `web/src/pages/settings/*.tsx`, `web/src/types/index.ts`, `web/src/lib/roles.ts`, `web/src/App.tsx`, `web/src/i18n/*.ts`, `web/src/demo/mockApi.ts`. **Every PR below that touches those files is scheduled strictly after nixie merges.**
- **skipjack** owns `backend/internal/handler/health.go` + the `/health` APP_VERSION DECISIONS entry. **Every PR below leaves `health.go` alone** and consumes `h.Cfg.AppVersion` only after skipjack merges.
- **mojarra** owns `docs/rehearsal-taq-25.md`. **No PR below touches `docs/`** (per task constraint). If `docs/ops/README.md` or `docs/release-notes.md` need updates they are deferred to a trailing docs-only PR after mojarra merges.

| PR # | Scope | Touches | Depends on | Gate |
|---|---|---|---|---|
| **PR 1** | Agent skeleton: Go binary `backend/cmd/garda-host-agent/`, the systemd unit, `install.sh` step to install it; **no web UI, no API routes** | `backend/cmd/garda-host-agent/**`, `install.sh` (append-only `install_host_agent` function), `infra/systemd/garda-host-agent.service` (new), `backend/go.mod`, new unit tests | — | `go test ./backend/cmd/garda-host-agent/…`; `ci-installer.yml` reruns and still passes (host-agent installs idempotently) |
| **PR 2** | Signed-tag verify: CD workflow adds `cosign sign` + `cosign attest`; agent verifies | `.github/workflows/cd-deploy.yml` (append-only new steps), `backend/cmd/garda-host-agent/verify.go` | PR 1 | New `cosign verify` smoke in `ci-infra.yml`; first `v0.1.0` release tagged and verified end-to-end on a staging host |
| **PR 3** | Private-registry token: `install.sh --ghcr-token`, `.env` write, `docker login` wrapped by the agent on token change | `install.sh` (flag + `.env` write), `infra/scripts/deploy.sh` (unchanged), `backend/cmd/garda-host-agent/token.go` | PR 1 | `ci-installer.yml` extended: install with `--ghcr-token`, confirm `.env` holds it mode 0600, `docker login` succeeds |
| **PR 4** | Update API: `POST /system/update/plan`, `/apply`, `GET /update/stream` + SSE; audit log; authN with fresh-OTP guard | `backend/internal/handler/system.go` (extend, **not** `health.go`), `backend/internal/middleware/*` (add fresh-OTP), `backend/internal/handler/handler.go` (route mount), `backend/cmd/securepatrol/main.go` (one line — hot spot per CLAUDE.md, small diff) | PR 1, PR 2, PR 3 | New integration test using embedded Postgres + a stubbed agent socket |
| **PR 5** | Web UI: *Settings → System status → Prepare update / Apply update*, SSE subscriber | `web/src/pages/settings/system-status.tsx`, new `web/src/pages/settings/system-update.tsx`, `web/src/types/index.ts`, `web/src/i18n/en.ts`, `web/src/i18n/id.ts`, `web/src/lib/roles.ts` (capability `canStartUpdate`) | PR 4, **and nixie's PR 25 merged** | `npm run e2e` with the demo mode mocking the update stream |
| **PR 6** | CI migration-pair gate | `.github/workflows/ci-backend.yml` (new `migrations` job), `backend/internal/db/migrations_pair_test.go` (new), header check on every existing `*.down.sql` | — (independent) | Green on all existing 21 migration pairs on the first run |

Hot-spots per `CLAUDE.md:20-22`: `backend/cmd/securepatrol/main.go` (one line in PR 4), `backend/internal/model/models.go` (untouched), `web/src/types/index.ts` and `web/src/App.tsx` (PR 5 only, strictly after nixie). Every diff kept small and rebased immediately.

---

## 6. Threat model deltas

The host-agent is a NEW privileged path. Mitigations per vector:

- **RCE on the box via a crafted update manifest** — Mitigated: the request file has exactly one semantic field (`target: v…`), re-validated against the strict version regex before any `exec`; `argv` for every subprocess is a hardcoded argv0 + typed args; no shell interpolation; the state machine runs the agent's own code, not user-supplied scripts. Agent runs as a non-root user with `NoNewPrivileges` and empty `CapabilityBoundingSet` — a successful RCE inside the agent is still **not** root and cannot `apt-get install` anything.
- **Supply-chain compromise of the GHCR private image** — Mitigated by D-TBD(114): the agent verifies cosign signatures bound to `cd-deploy.yml@refs/tags/v*` on this repo before `up`. A rogue image pushed with the registry token alone (no CI run) lacks the OIDC signature and fails verify. The registry token's `read:packages`-only scope means a leaked token cannot *push* a replacement at all.
- **Compromised vendor signing key** — With keyless cosign the "key" is a 10-minute Fulcio certificate; there is no durable key to steal. A compromised GitHub Actions identity remains possible (a rogue PR that modifies `cd-deploy.yml`); the required-reviewers environment (`cd-deploy.yml:172`) and the `verify` job's ancestry check (`cd-deploy.yml:60-63`) are the mitigation. If keyed cosign is adopted later (TBD-1), key custody becomes a new failure mode.
- **Compromised registry token on one customer** — D-TBD(115): per-customer tokens, `read:packages`-only; one leak lets an attacker **pull** our images, **not** push. Blast radius bounded to that customer; rotation revokes immediately.
- **Insider at the vendor pushing an unsigned / malicious image** — Only CD-workflow-signed images verify. A direct `docker push` to GHCR with vendor creds fails the agent's cosign verify step and the update halts at `Failed_Verify`. Residual: an insider who merges a malicious PR to `init` and tags it. Mitigation is the human review gate on `init` (CLAUDE.md coordination + required reviewers on `production`), outside this design.
- **Compromised web UI JWT attempting to trigger an update** — The API requires `platform-admin` + fresh OTP (≤10 min); an XSS-exfiltrated bearer token is useless without the OTP step. `PLATFORM_ADMIN_REALMS` must be non-empty; the button is hidden and 403 otherwise.
- **Rollback to a known-vulnerable image** — The state machine only rolls back to the `previous_version` recorded at `Applied`. The UI's **manual rollback** button (TBD or a later PR) must refuse any target that is not the recorded previous, and emit an audit entry. Rolling back to an arbitrary old vulnerable release is not a feature.
- **Migration race: update applied but migration pending, parallel requests see half-applied schema** — `Applying` runs `compose up -d --wait`; the API container migrates on startup (`main.go:109-114`) and does **not** start answering requests until `Listen` after migration (`main.go:222-226`). `wait` returns only when every service is healthy. So a request that reaches an API container is behind the migration. The web proxy (`nginx`) buffers during the `up`; requests queue or 503 for the ~10-20s window.

---

## Summary (as requested)

### TL;DR (3 lines)
1. Build `garda-host-agent` as a **systemd service**, non-root in the `docker` group, talking to the API over a **Unix socket with SSE**; six PRs (agent, cosign verify, token, API routes, UI, CI pair-gate), each scheduled around the three in-flight branches.
2. Release images are **private on GHCR**, signed **keyless with cosign** against the CD workflow's GitHub OIDC identity, and the agent **fails closed** if verify fails; per-customer `read:packages`-only PAT lives in `.env` and rotates yearly.
3. Every migration already ships a `down.sql` (audited 017-021) — a new **CI `up → down → up` pair-gate** locks the convention, and the agent's rollback state consumes it.

### Delivery shape + protocol (one sentence each)
- **Delivery shape**: systemd service on the host, running as a dedicated non-root user in the `docker` group with `NoNewPrivileges` + empty capability set.
- **Protocol**: REST over a Unix domain socket at `/run/garda-host-agent.sock`, with SSE on the same socket for progress.

### Top 3 threat-model risks + mitigations (one line each)
- **Supply-chain compromise of a release image** → cosign keyless verify against `cd-deploy.yml@refs/tags/v*` before `compose up`; fail closed.
- **API container takeover writing a crafted update request** → single-field wire (`target: v…`), re-validated regex before any `exec`; agent only runs hardcoded argv, not shell.
- **Web UI JWT theft** → platform-admin + fresh OTP (≤10 min); button hidden while `PLATFORM_ADMIN_REALMS` empty.

### TBDs (3, cap met)
1. Fulcio/Rekor egress reachability vs a keyed cosign fallback — decide after the first real customer install.
2. Host-agent self-update channel — default "no self-update; via installer re-run"; flag for owner.
3. `Needs_Human` alert kind — reuse `ops_alert_rules` with a new op kind, exact shape pending operator review.

### Current DECISIONS.md head at report time
**D-110** at `DECISIONS.md:1347` ("A deactivation never cuts off the SOS of a running shift"). Skipjack is landing one or two numbers above that; draft entries here start at **D-113** with a +2 cushion.
