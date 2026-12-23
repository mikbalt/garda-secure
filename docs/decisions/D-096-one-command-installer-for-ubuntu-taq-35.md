---
status: Accepted
date: 2026-12-08
supersedes: []
superseded_by: []
amends: []
amended_by: [D-197]
---
# D-096 - One-command installer for Ubuntu (TAQ-35)
- **Date:** 2026-12-08 · **Status:** Accepted
- `install.sh` at the repository root is a wrapper: host checks, missing packages
  and Docker, clone, then `make env`, `certs`, `preflight`, `up` and health checks.
  The make targets stay the way to operate the stack.
- It never overwrites: `.env` and the certificate are created only when absent, the
  source tree is never updated, and it refuses data volumes without their `.env`
  or a stack that runs from another directory. A re-run dumps the databases first
  if they are running.
- Only a tree with GARDA's Makefile is run as root. The documented command pins the
  script and the source to one tag or commit (`--ref`).
- `backup-db.sh` neither counts nor rotates the sets labelled `install-rerun`, so
  retrying a run cannot delete a pre-deploy dump.
- The off-site repository is bind-mounted with `rslave` propagation, so a disk or
  NAS mounted after the start receives the copies. `docker-compose.local.yml`
  drops it for Docker Desktop.
- It builds the images on the server (`VERSION=dev`), because there is no published
  release yet. Upgrades stay `deploy.sh` (runbook §7).
- It installs Docker only when there is none, and does not change the firewall.
- No appliance image: it would need its own build, update and secret-reset story.
- Not decided here (owner): domain and certificate handling, licence, which
  distributions and server sizes are supported. The installer takes `--host`, uses
  the private CA, and warns outside Ubuntu 24.04 x86_64.
