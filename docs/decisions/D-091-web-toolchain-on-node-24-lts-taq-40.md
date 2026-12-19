---
status: Accepted
date: 2026-12-08
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-091 - Web toolchain on Node 24 LTS (TAQ-40)
- **Date:** 2026-12-08 · **Status:** Accepted
- The web app builds and tests on Node 24 LTS: `ci-web.yml`, the builder stage
  of `web/Dockerfile` and `@types/node` move together. The runtime image is
  still nginx; no Node runs in production.
