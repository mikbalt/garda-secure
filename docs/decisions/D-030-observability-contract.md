---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-030 — Observability contract
- **Date:** 2026-10-12 · **Status:** Accepted (audit BE-O1, INF-M1/M2)
- Metric names `sp_*` are a contract (runbook §8). API `/metrics` is never
  proxied publicly; `/health` and `/ready` are. Worker `/health` + `/metrics` on
  `:9091`; health requires dispatcher + scheduler ticks < 60 s. 5xx bodies carry
  `request_id`. Prometheus + Alertmanager (e-mail) + provisioned Grafana, bound
  to localhost (`docker-compose.ops.yml`).
