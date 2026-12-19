---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: []
amended_by: [D-052]
---
# D-034 — Deployment model
- **Date:** 2026-10-12 · **Status:** Accepted (audit INF-*)
- One `SERVER_HOST` drives every URL, the cert SAN and realm redirect URIs;
  `make preflight` enforces consistency and strong secrets. Private,
  name-constrained CA by default (install the CA on tablets/PCs).
- Object storage = Silo (maintained MinIO fork) pinned by digest — the
  community `minio/minio` images are gone.
- Staff OTP is enforced by `keycloak-config.sh` (`mfa-required` composite role
  + `browser-mfa` flow), not by realm import. `/auth/admin` and the master realm
  only from `ADMIN_ALLOW_CIDRS`.
- Least privilege: separate DB roles, restricted MinIO users, hardened
  containers, log rotation.
- CD: images built once in CI and pushed to GHCR, deploy gated on green CI for
  the tag, `production` approval, SSH host-key pinning, pre-deploy dumps, keep
  3 image versions. `COMPOSE_FILE` lists infra/app/ops so plain
  `docker compose up -d` works.
