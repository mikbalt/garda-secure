# GARDA — Operations

For the single operator running the on-premise stack (PRD NFR-01, NFR-07, NFR-09).
The product was renamed from SecurePatrol to GARDA; internal identifiers (Go module,
binary `securepatrol`, Docker network/images, database and MinIO names, Keycloak
realm and client IDs such as `securepatrol-web`, metric prefix `sp_`) still use
`securepatrol` on purpose and are not renamed.
All commands run on the server from `infra/` unless noted. Audit IDs (INF-…, BE-…)
refer to [docs/audit-2026-10.md](../audit-2026-10.md).

> `infra/.env` is a Docker Compose env file, **not** a shell script (values contain
> spaces and `<`). Never `source` it; the scripts in `infra/scripts/` read it safely.

Plain-language version for day-to-day checks: [operator guide](../operator-guide.md).

## Pages

| Page | Task |
|---|---|
| [install.md](install.md) | First install: one-command installer, by hand, database roles |
| [keycloak.md](keycloak.md) | Users, roles, MFA, realms, master realm hardening, Keycloak settings and upgrades |
| [client-companies.md](client-companies.md) | Client companies inside one vendor (`VENDOR_REALM`), client users, contract end |
| [tablets.md](tablets.md) | Shared post tablets: approve, revoke, QR codes, patrol schedules, kiosk / MDM |
| [notifications.md](notifications.md) | E-mail and WhatsApp channels, live delivery test, pre-release live-alert smoke, ops alerts, daily anchor, push (Web Push, FCM) |
| [backups.md](backups.md) | Backups, *System status*, monthly and full restore drills, restoring one database |
| [certificates.md](certificates.md) | Private CA, leaf rotation and rollback, CA rotation, locked-out box, Let's Encrypt |
| [releases.md](releases.md) | Releases, deploys, rollback across migrations, deactivating a guard on shift |
| [monitoring.md](monitoring.md) | Grafana, Prometheus, health endpoints, SLOs, metric contract, tuning, logs |
| [components.md](components.md) | Object storage, image pinning, container hardening, nginx |
| [security.md](security.md) | Security settings, rate limits, audit log, data retention, tablet health |
| [signer.md](signer.md) | Signer service: key, pins, backup, rotation, loss, its own record, client verification |
| [troubleshooting.md](troubleshooting.md) | The symptom table: what you see and what to check |

Alerts: each Prometheus alert has its section in the alert catalogue
[docs/alerts.md](../alerts.md) (the `runbook_url` of every rule points there).

Records of past rehearsals: [Keycloak 24 → 26 (TAQ-11)](../rehearsal-taq-11.md),
[Let's Encrypt tooling on Pebble (TAQ-10)](../rehearsal-taq-10.md).

Repo-tidy audit (deletion and consolidation candidates, 2026-12-22): [repo-tidy-20261222.md](repo-tidy-20261222.md).

## Old runbook section numbers

These pages were one file, `runbook.md` in `docs/`, until TAQ-117. Older text that cites "runbook §N":

| Old section | Now |
|---|---|
| §1 First install | [install.md](install.md); the local development paragraphs: [backend/README.md](../../backend/README.md#local-stack) |
| §2 Keycloak: users, roles, MFA | [keycloak.md](keycloak.md); *Client companies inside one vendor*: [client-companies.md](client-companies.md); the 24 → 26 rehearsal: [rehearsal-taq-11.md](../rehearsal-taq-11.md) |
| §3 Tablets | [tablets.md](tablets.md) |
| §4 Notifications | [notifications.md](notifications.md) |
| §5 Backups and restore | [backups.md](backups.md) |
| §6 Certificates | [certificates.md](certificates.md); *Verified how*: [rehearsal-taq-10.md](../rehearsal-taq-10.md) |
| §7 Releases, deploys and rollback | [releases.md](releases.md) |
| §8 Monitoring | [monitoring.md](monitoring.md) |
| §9 Component notes | [components.md](components.md) |
| §10 Security settings, audit log and limits | [security.md](security.md); *Signer service*: [signer.md](signer.md) (code internals: [backend/README.md](../../backend/README.md#signer-internals)) |
| §11 Troubleshooting | [troubleshooting.md](troubleshooting.md) |
