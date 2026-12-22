---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-168 - The scheduled off-site run never creates the restic repository; only a run started by hand does
- **Status.** accepted (2026-12-22, TAQ-121).
- **Context.** `offsite.sh` ran `restic init` whenever `restic cat config` failed. With the off-site disk not
  mounted, `/repo` is an empty directory on the system disk, so the nightly run created a new repository there
  and reported success. With a wrong password it also tried `restic init`. To restic an empty directory is the
  same as a first run (exit 10), so the exit code alone cannot tell "not mounted" from "new disk".
- **Decision.** `ensure_repo` reads the exit code of `restic cat config`: 0 goes on, 12 (wrong password or no
  key) and any other code fail the run without touching the repository. 10 (no repository) creates one only
  when `OFFSITE_INIT=1`, which `entrypoint.sh run` (`make offsite-backup`) sets. Cron calls `offsite.sh`
  directly and `check` never creates one, so an unattended run on a missing repository fails, writes
  `sp_offsite_backup_last_result 0` and `OffsiteBackupFailed` fires.
- **Consequence.** A new or swapped disk needs one `make offsite-backup` by hand after it is mounted; the
  install summary already says so. Running it by hand with the disk not mounted still creates a repository on
  the system disk: the person running it is the check. The password and repository credentials are never logged.
- **Test.** `test-e2e-stack.sh offsite-guards` runs the real image against an empty directory and a wrong
  password and fails if `restic init` runs or the run reports success.
