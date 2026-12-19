---
status: Accepted
date: 2026-12-19
supersedes: []
superseded_by: []
amends: [D-097]
amended_by: []
---
# D-145 - Realm in the alert subject, Grafana operator-only, tenancy problems as an in-app ops event (observability PR 4)
- **Status.** accepted. Owner decisions 1, 2 and 8 of `docs/observability.md` (2026-12-19).
- **Decision.** Alertmanager keeps one recipient, `ALERT_EMAIL_TO`; it groups by `[alertname, realm, severity]` and the
  subject ends with `realm <x>` when the alert carries a `realm` label (nothing when it does not). Per-realm routing stays a
  commented pattern. Grafana, Prometheus, Alertmanager, the exporters and the signer publish on `127.0.0.1` or not at all;
  CI (`validate-compose`) fails otherwise. Grafana sets `GF_AUTH_ANONYMOUS_ENABLED=false` and `GF_AUTH_BASIC_ENABLED=true`
  explicitly; nginx gets no Grafana proxy. The Prometheus rule `TenancyDataInconsistent` is removed. `CheckTenancy` (every
  5 minutes, api and worker) now publishes `ops_tenancy_inconsistent` to the platform-admin `ops_alert_rules` while any
  problem exists, once per UTC day (`DedupeKey ops:tenancy_inconsistent:<date>`, idempotent across both processes). Its only
  param is `count`; the problem lines name clients and sites, so they stay in the API log. `sp_tenancy_errors` stays for
  dashboards.
- **Alternatives.** Keep the Prometheus alert beside the event: rejected, the platform-admin fixes it, not the operator
  (decision 8). Send the problem lines in the event: rejected, client names and site ids would leave the app. Raise only on
  a 0 -> N change: rejected, it needs state and is lost on restart; a daily repeat matches `ops_backup_stale`.
- **Consequences.** `GET /notifications/ops-event-types` lists `ops_tenancy_inconsistent`. A box without an ops rule for it
  gets no tenancy notification at all (the log line and the metric remain); runbook §2 says where to subscribe.
- **References.** `jobs/tenancy.go`, `notification/notifier.go`, `infra/alertmanager/alertmanager.yml.tmpl`,
  `infra/docker-compose.ops.yml`, `.github/workflows/ci-infra.yml`. Links D-027, D-030, D-144.
