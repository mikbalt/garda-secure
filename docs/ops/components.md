# Component notes

* **Object storage (INF-D2):** MinIO Inc. stopped publishing community images
  (`minio/minio` no longer exists on Docker Hub). The stack uses **Silo**
  (`pgsty/silo`, the Pigsty-maintained fork of the last open-source MinIO; same
  `MINIO_*` variables, `/minio/*` routes, metrics and on-disk format) and `pgsty/mc`,
  pinned by tag **and digest**. Before each upgrade read the fork's release notes.
  Alternatives if the fork stalls: build MinIO/Silo from source in CI from a pinned
  tag (we already push images to GHCR), or migrate to another S3 server (Garage,
  SeaweedFS, Ceph RGW) — the API only needs S3 GET/PUT, presigned GET and versioning;
  migrate data with `mc mirror`.
* **Images** are pinned to minor/patch tags (Silo, mc and Keycloak also by digest);
  Dependabot proposes updates (Keycloak and Postgres majors are ignored — they need a
  planned migration, [Keycloak](keycloak.md#upgrading-keycloak-24--26-and-every-later-26x-release)). Keycloak minor/patch updates migrate its database too: deploy
  them with the [*Upgrading Keycloak*](keycloak.md#upgrading-keycloak-24--26-and-every-later-26x-release) steps (backup, smoke test).
* **Container hardening:** `no-new-privileges` everywhere; api/worker/web read-only
  with tmpfs and no capabilities (api/worker run as a non-root user); edge nginx
  read-only; exporters read-only without capabilities; memory limits on Keycloak,
  MinIO, Prometheus, Grafana (`*_MEM_LIMIT` in `.env`). cAdvisor runs privileged
  (host metrics).
* **Least-privilege object storage (INF-S5):** with `MINIO_APP_ACCESS_KEY/SECRET_KEY`
  set (default for `make env`), `minio-init` creates a user limited to the photos and
  backups buckets (no delete) for the API/worker, and with `MINIO_OFFSITE_*` a
  read-only user for the off-site job. Empty = root credentials (old behaviour).
  Uploaded photos cannot be replaced (the API refuses overwrites, the photos bucket
  is versioned); EXIF/GPS metadata is removed before storage.
* **nginx:** upstreams re-resolve via Docker DNS (no 502 after redeploys); every
  location sends the full proxy header set (`snippets/proxy-common.conf`):
  `X-Real-IP $remote_addr`, and `X-Forwarded-For` is the client address only (a
  client-supplied value is never appended). Rate limits for the API (30 r/s, burst
  200, SOS never limited), the token endpoint (1 r/s, burst 30) and `/auth`; the API
  adds its own per-user/per-tablet limits ([Security](security.md)).
