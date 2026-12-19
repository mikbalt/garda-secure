---
status: Accepted
date: 2026-12-19
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-154 - Every Prometheus alert has a catalogue section and a runbook_url to it (TAQ-115)
- **Status.** accepted (2026-12-19).
- **Decision.** `docs/alerts.md` is the one place that says, per alert, what it means, who it pages, what to check first,
  how to acknowledge it and what resolved looks like; it links runbook sections instead of copying them. Each alert is a
  `### <AlertName>` heading. Every rule in `infra/prometheus/alerts.yml` carries
  `annotations.runbook_url: https://github.com/mikbalt/garda-secure/blob/init/docs/alerts.md#<alertname lower-cased>`;
  rules that share a name (critical and warning burn rates) share the section. `infra/scripts/check-alert-catalogue.py`
  (stdlib only) fails when a rule has no section, a `###` section has no rule, or a `runbook_url` is missing or points
  elsewhere. It runs as job *Alert catalogue* in `ci-text.yml`, so docs-only PRs run it too, next to a step that proves
  it fails on a broken copy.
- **Consequences.** A new or renamed alert needs its section in the same PR. `alerts_test.yml` lists the `runbook_url`
  in `exp_annotations`, because promtool compares annotations exactly.
- **References.** `docs/alerts.md`, `infra/scripts/check-alert-catalogue.py`, `.github/workflows/ci-text.yml`,
  `infra/prometheus/alerts.yml`, `infra/prometheus/alerts_test.yml`.
