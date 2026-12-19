---
status: Accepted
date: 2026-10-08
supersedes: []
superseded_by: []
amends: []
amended_by: [D-031]
---
# D-021 — CI/CD
- **Date:** 2026-10-08 · **Status:** Accepted
- Production deploys run only from a version tag (`v*`) or a manual
  `workflow_dispatch` with a branch/tag — never on every push. The server
  checks out that ref and runs the compose stack from `infra/` with
  `--wait`, so an unhealthy service fails the deploy. Mail notification
  is sent only when the SMTP secrets are configured.
- `gosec` is pinned to v2.20.0 (newer versions need Go ≥ 1.25; the repo
  targets Go 1.22).
- Mobile CI is manual-only while the app is deferred (D-017).
