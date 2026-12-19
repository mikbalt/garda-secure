---
status: Accepted
date: 2026-12-08
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-107 - The off-site backup image ships no AGPL `mc`; rclone is built with two backends
- **Date:** 2026-12-08 · **Status:** Accepted; the licence reading below is not legal advice
- The image copied `mc` (AGPL-3.0) from `pgsty/mc` without its licence or any way to get the source. It now mirrors the buckets
  with `rclone sync`. No tag or release existed, so no released image carried `mc`.
- rclone (MIT) is compiled in the image build from `infra/backup-offsite/rclone/` with the `local` and `s3` backends only. The
  official rclone 1.76.0 binary also links `github.com/cloudsoda/sddl` under LGPL-3.0 (SMB support). The build fails if a linked
  module has no licence file or a GPL-family one. Two are MPL-2.0 (`hashicorp/go-cleanhttp`, `hashicorp/go-retryablehttp`),
  unmodified; the notice says where their source is.
- `/usr/share/licenses/` in the image holds `NOTICE`, the restic, rclone, Go and module licence texts (the modules of both
  binaries, read from the binaries at build time; restic has one MPL-2.0 module, `hashicorp/golang-lru`), the built versions and
  the list of Alpine packages with their licences. CI checks this in the built image (CI - E2E stack).
- `minio-init` and the restore commands in the runbook still run the `pgsty/mc` image as published; we do not copy or push it. An
  offline bundle or registry mirror of the stack's images would be distribution, of `mc` and of Silo (AGPL-3.0).
- Not covered: every image we push also holds Alpine's GPL packages (busybox, apk-tools and others) from the base image, without
  the GPL texts or source; the libraries of our Go binaries and the web bundle ship without licence texts (D-105 follow-up).
- Also fixed: a failed bucket mirror was reported as a successful backup. A run in which a bucket or the config bundle cannot be
  copied still snapshots everything else, is reported as failed, and skips `forget --prune`, so incomplete snapshots do not push
  complete ones out of retention (the repository grows until the cause is fixed).
