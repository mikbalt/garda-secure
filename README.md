# GARDA

[![CI](https://img.shields.io/github/actions/workflow/status/mikbalt/garda-secure/ci-e2e-stack.yml?branch=init&label=CI)](https://github.com/mikbalt/garda-secure/actions/workflows/ci-e2e-stack.yml)
[![Last commit](https://img.shields.io/github/last-commit/mikbalt/garda-secure/init?label=snapshot)](https://github.com/mikbalt/garda-secure/commits/init)
[![License](https://img.shields.io/github/license/mikbalt/garda-secure)](LICENSE)
[![Stars](https://img.shields.io/github/stars/mikbalt/garda-secure?style=flat)](https://github.com/mikbalt/garda-secure)

Enterprise-grade security patrol, attendance and incident management, self-hosted
on one on-premise server so client data stays on site.

## Why GARDA

Security operations today still run on paper books, WhatsApp groups and spreadsheets.
GARDA replaces that with one dashboard the ops manager, HR and the client all share,
and one tablet app guards use at the post — online or offline. The whole stack is one
Docker Compose deploy a single operator can run.

## What it does

- Guards clock in and out, scan checkpoint tags and file incidents, defects and visitor
  logs from a shared post tablet — PIN unlock, works offline, syncs when the link is back.
- A hold-to-fire **SOS** reaches the supervisor within seconds; it works from the lock
  screen without a PIN.
- Patrols run against a schedule; missed checkpoints raise an **SLA alert** on their own.
- HR gets daily attendance, a monthly recap and the "Rekap jam kerja" hours CSV for Excel,
  with no manual timesheets (D-190).
- Tablets get push notifications over Firebase (FCM) once the operator adds a key (TAQ-9);
  report pages can be shared to WhatsApp from the browser (D-138).
- The site owner opens one read-only view and sees the patrol live, without calling ops.
- Every export carries a **hash chain and a signed head** — anyone with the verifier
  can prove the records were not changed after the fact.
- Multiple clients run on the same server, each isolated by its own Keycloak realm and
  site scope.
- **Night Desk** tablet UI is designed for low-light shifts and tired eyes
  (see [screenshots](#screenshots)).

The product was formerly called *SecurePatrol*; the Go module, `securepatrol` binary,
realm and database names keep that name — the user-facing brand is GARDA.

## Who uses it

| Role | Where | What they do |
|---|---|---|
| Guard | Tablet (shared post device) | Clock in/out, patrol, incidents, SOS |
| Shift supervisor | Tablet + web | Team status, acknowledge SOS and incidents |
| Admin / Ops manager | Web | Sites, schedules, guards, reports, settings |
| HR / Payroll | Web | Read attendance, pull monthly recap |
| Client (site owner) | Web, read-only | Live patrol status, own-site reports |
| Platform admin (operator) | Web | Install-wide settings, backups, ops alerts |

## Screenshots

Tablet, Night Desk design — lock / PIN, home and patrol running (see
[mobile/docs/before-after/night-desk/](mobile/docs/before-after/night-desk/)):

| Lock / PIN | Home | Patrol running |
|---|---|---|
| [tablet_1_lock_pin.png](mobile/docs/before-after/night-desk/tablet_1_lock_pin.png) | [tablet_2_home.png](mobile/docs/before-after/night-desk/tablet_2_home.png) | [tablet_3_patrol_running.png](mobile/docs/before-after/night-desk/tablet_3_patrol_running.png) |

## Deploy

- **One-command install on a fresh Ubuntu server:** [`install.sh`](install.sh)
- **Operations runbook** — install, TLS and Keycloak, backups and restore drill,
  deploy and rollback, monitoring: [docs/ops/README.md](docs/ops/README.md)
- **Operator and maintenance guide** (non-dev, plain English / Bahasa Indonesia):
  [docs/operator-guide.md](docs/operator-guide.md) ([ID](docs/operator-guide.id.md))
- **Bring the stack up by hand:** the `up` target in [infra/Makefile](infra/Makefile)
  (preflight, start services, configure Keycloak)

## Develop

The quickest look needs only Node 24 and npm: the web dashboard in demo mode, on sample
data, with no backend or Keycloak. The commands are the same in PowerShell (Windows) and
bash (WSL/Linux):

```sh
git clone https://github.com/mikbalt/garda-secure.git
cd garda-secure/web
npm ci
npm run dev:demo
```

Then open `http://localhost:5173`. Each part has its own guide, with PowerShell and bash
steps where they differ:

- Backend (API, worker, signer, test users): [backend/README.md](backend/README.md)
- Web dashboard: [web/README.md](web/README.md)
- Tablet app: [mobile/README.md](mobile/README.md)
- Infra (local Docker stack): infra setup docs in progress; until then, the local
  development paragraph of [backend/README.md](backend/README.md#local-stack)

How the parts fit together: [ARCHITECTURE.md](ARCHITECTURE.md). Working rules for this
repo: [CLAUDE.md](CLAUDE.md).

## Docs

- Requirements: [SecurePatrol PRD-v3.md](SecurePatrol%20PRD-v3.md)
- API contract: [docs/api.md](docs/api.md)
- Architecture decisions (append-only): [docs/decisions/](docs/decisions/README.md)
- Claims and Done log: [PROGRESS.md](PROGRESS.md); open work: Linear (team TAQ)
- Web design system: [web/DESIGN.md](web/DESIGN.md), Graphite brand: [web/GRAPHITE.md](web/GRAPHITE.md)
- Tablet app: [mobile/README.md](mobile/README.md)
- Tamper-evidence proof pack and export verifier: [docs/tamper-evidence/](docs/tamper-evidence/),
  [docs/chain-verification.md](docs/chain-verification.md) ([ID](docs/chain-verification.id.md))
- Latest audit: [docs/audit-2026-10.md](docs/audit-2026-10.md); load test: [docs/load-test.md](docs/load-test.md)
- Maintenance and dependency policy: [docs/maintenance.md](docs/maintenance.md)
- Working in this repo (incl. multi-agent rules): [CLAUDE.md](CLAUDE.md)
- Branding and app icon: [branding/README.md](branding/README.md)

## Security / TLS

Every server has a public DNS name and a Let's Encrypt certificate that the installer gets
(D-197) — see [docs/ops/certificates.md](docs/ops/certificates.md).
To report a vulnerability, see [SECURITY.md](SECURITY.md).

## Support

Self-hosted, standard tier (business-hours WIB, product bugs only) — see [SUPPORT.md](SUPPORT.md).

## Tech stack

| Layer | Technology |
|---|---|
| API | Go 1.26 + Fiber v2 |
| Auth | Keycloak 26 (OIDC, RBAC, enforced TOTP for staff) |
| Database | PostgreSQL 16 |
| Object storage | S3-compatible (Silo — maintained MinIO fork) |
| Cache / queue | Redis 8.6.10 |
| Web | React 19 + Vite + TanStack Query |
| Tablet | Flutter 3.50.3 (Dart >=3.14) |
| Reverse proxy | nginx 1.30 (TLS, CSP, rate limits) |
| Monitoring | Prometheus + Alertmanager + Grafana |
| Backups | pg_dump to object storage + encrypted off-site restic copy |
| Orchestration | Docker Compose |

## Licence

Proprietary, all rights reserved — **not open source.** The source is published so it
can be read; using, deploying or copying it (including through the installer above)
needs prior written permission. See [LICENSE](LICENSE). Third-party components keep
their own licences.

Contact for licensing, deployment or contributions: see repository owner on GitHub
([mikbalt/garda-secure](https://github.com/mikbalt/garda-secure)).
