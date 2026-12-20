---
status: Accepted
date: 2026-12-20
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-163 - Probe routes are not counted at the metrics source; each SLI is recorded once per window; the SLO budgets are a recording rule
- **Status.** accepted (2026-12-20, TAQ-107). D-030's metric names and D-156's SLO targets do not change.
- **Context.** "Probe traffic is not API traffic" was enforced by hand with a `route!~"/health|/ready|/metrics"`
  filter in 10 places (8 in `alerts.yml`, 2 in the Overview dashboard) and missed in 5 (`APILatencyHigh` and the
  Requests/s, Latency, 5xx ratio and Slowest routes panels), so the SLO and the dashboards counted different traffic.
  The SLO numbers 0.005 and 0.01 were written 10 times, and the API rules grouped `by (realm)` on a metric that has
  no realm label.
- **Probes are dropped at the source.** `metrics.Fiber()` does not record `sp_http_requests_total` or
  `sp_http_request_duration_seconds` for the routes in `metrics.probeRoutes` (`/health`, `/ready`, `/metrics`). It
  matches the resolved route pattern, so `HEAD /health` and `/health/` are skipped too and an unknown path still
  counts as `unmatched`. The error is rendered first, so a failing `/health` still answers 503 to Docker and the
  blackbox exporter. The metric names stay (D-030). Probe health stays visible through `up{job="api"}`,
  `probe_success` and the Docker healthcheck. The three paths are also written at the route registration in
  `main.go`, which carries a comment pointing here.
- **One SLI ratio rule per window.** Group `securepatrol-slo` records `sp:http_errors:ratio_rate<w>` and
  `sp:sos_delivery_slow:ratio_rate<w>` for 5m, 30m, 1h and 6h: 8 rules in one idiom, no route filter, no
  `by (realm)`. `sp:http_requests:rate<w>` and `sp:http_errors:rate<w>` are gone. There is no per-client API SLO; one
  would need a realm label on the HTTP metrics and its own design.
- **The SLO budgets are a recording rule.** `sp:slo_error_budget:ratio{slo="api"}` = 0.005 and `{slo="sos"}` = 0.01
  are the only copy of the targets. They come first in the group, so the burn-rate alerts that follow read them with
  `scalar(...)`, and the Overview budget panels divide by the same series. A missing or misspelled budget rule makes
  `scalar()` NaN and the alert never fires; the positive cases in `alerts_test.yml` catch that.
- **Kept.** No 30-day recording rule: the budget panels compute `rate([30d])` when opened. 0/0 without traffic stays
  NaN, so no alert fires. Alert names, `for`, labels and annotations do not change.
