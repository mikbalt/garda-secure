---
status: Accepted
date: 2026-12-19
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-156 - Chain verification runs hourly per site; SLOs are API 99.5 % and SOS 99 % within 60 s (observability)
- **Status.** accepted. Owner decisions 4 and 7 of `docs/observability.md` (2026-12-19), the two that D-144 to D-146 do
  not record. Entry written 2026-12-19 (TAQ-114); both are already built.
- **Chain verification.** The worker's `chain_verify` job runs every hour (`backend/internal/jobs/scheduler.go`) and
  checks every active site from its newest signed head (D-148). Revisit the interval if
  `sp_job_runs_total{job="chain_verify"}` run time goes above 5 minutes. Metrics name the realm only (section 10).
- **SLOs.** API availability: 99.5 % of requests (probes excluded) without a 5xx over 30 days. SOS delivery: 99 % of
  sends within 60 s of the SOS over 30 days. `infra/prometheus/alerts.yml` (`securepatrol-slo`, burn-rate alerts
  `APIAvailabilityBurnRate` and `SOSDeliveryBurnRate`, tested in `alerts_test.yml`) and the Overview dashboard's error
  budget panels use these numbers.
