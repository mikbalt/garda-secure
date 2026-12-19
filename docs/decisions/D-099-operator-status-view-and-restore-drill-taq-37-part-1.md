---
status: Accepted
date: 2026-12-08
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-099 - Operator status view and restore drill (TAQ-37, part 1)
- **Date:** 2026-12-08 · **Status:** Accepted
- `GET /system/status` and *Settings → System status* are **`platform-admin` only**
  (`PLATFORM_ADMIN_REALMS`, D-032): version and backups concern the whole install, so a
  client company's `admin` gets 403. They read only. No migration.
- Running version = the image tag Compose runs (`APP_VERSION=${VERSION}`). `dev` builds
  report no version; the update state is then unknown.
- Newest release = highest `vX.Y.Z` tag of the repository, asked from `api.github.com`
  only when the page is opened (cached 6 h, 10 min after a failure), sending nothing
  about the install. `UPDATE_CHECK_URL=off` disables it, another URL replaces it.
- The off-site result is read from the metrics file of `backup-offsite` (volume
  `offsite-status`, read-only in the API), so it needs no Prometheus. Anything that
  cannot be known is shown as unknown, never as fine.
- `make restore-drill` restores the newest off-site dumps into a throwaway PostgreSQL;
  CI runs it on the full stack. It fails on a dump older than 36 h, a failed count, an
  empty login database or too little free disk. The status page calls the monthly
  integrity check overdue after 35 days. The full drill now restores the signer key before the
  signer starts and leaves the worker and the off-site job out of rehearsals.
- Starting an update or restore from the web is **not** decided:
  [design-taq-37-update-restore.md](../design-taq-37-update-restore.md).
