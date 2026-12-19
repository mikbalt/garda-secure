---
status: Accepted
date: 2026-10-07
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-019 — Deployment topology details
- **Date:** 2026-10-07 · **Status:** Accepted
- Keycloak uses its own database (`keycloak`) in the same Postgres server, created
  by `infra/postgres/init`. Keycloak runs in production mode (`start`) under
  `/auth` behind nginx; `KEYCLOAK_PUBLIC_URL` is both Keycloak's hostname URL and
  the token issuer prefix the API trusts.
- Browsers fetch photos through nginx on port **9443** (TLS) which proxies to MinIO
  preserving the Host header, so pre-signed URLs stay valid
  (`MINIO_PUBLIC_ENDPOINT=<host>:9443`). MinIO's own ports are bound to localhost.
- Web container gets runtime config (`/config.js`) from env vars; images are
  environment-independent.
- The API runs DB migrations on start; the worker waits for a healthy API.
