---
status: Superseded
date: 2026-12-11
supersedes: []
superseded_by: [D-198]
amends: []
amended_by: []
---
# D-129 - Leaf rotation keeps a single-slot `prev/` for one-step rollback ([TAQ-10](https://linear.app/taqyudin/issue/TAQ-10))
- Status: accepted 2026-12-11.

`infra/scripts/certs.sh` copies the current `nginx/certs/cert.pem` + `key.pem` into `nginx/certs/prev/*.prev` (dir mode 700, key mode 600) *before* the atomic `mv` that installs the new leaf. The slot has exactly one entry: each rotation overwrites it. `make certs-restore-previous` (new target; wrapper around `scripts/certs-restore-previous.sh`) verifies the backup against `ca.pem` and that the pair matches, swaps it back into place, and reloads nginx; the slot is consumed, so a second rollback needs another rotation first. `scripts/preflight.sh` warns when `nginx/certs/prev/` is present with the wrong mode. `.github/workflows/ci-infra.yml` → *scripts* runs the full rotate-then-rollback round trip on every PR.

- **Why.** A bad automatic rotation (wrong SAN, corrupt, clock glitch, nginx `-t` refuses to reload) locks operators out at dawn. One slot is enough to buy them the minutes to recover (`make certs-restore-previous`). The real path out of a repeated bad rotation is "rotate again, by hand", not more history slots.
- **Single slot, not a dated ring** (CEO pick on Architect TBD #1 = D). A `.history/<date>/` tree would need a retention policy, a GC, and would keep key material on disk for the lifetime of the box; the audit value of forensic replay does not justify that. One slot keeps the recovery flow and the disk footprint minimal.
- **Fail-closed on the live leaf.** The `cp` to `prev/` runs under `set -e`; if it fails, the script aborts before the atomic `mv` of the new leaf into place. The live leaf is never overwritten with a successor whose predecessor could not be saved.
- **Scope.** PR 2 of 4 for TAQ-10. PR 3 adds the daily systemd timer that drives rotation unattended; PR 4 updates the runbook. Architect brief `~/.orca/bots/architect/memory/garda-secure-tls.md` §2.5.1 (lines 371–388) and §5.2 PR 2 (lines 634–659).
- **References.** `infra/scripts/certs.sh` (prev/ block after `openssl verify`), `infra/scripts/certs-restore-previous.sh` (new), `infra/scripts/preflight.sh` (prev/ layout warning), `infra/Makefile` (`certs-restore-previous` target), `.github/workflows/ci-infra.yml` → *scripts* (round-trip rotate+rollback test).
- **Related.** D-128 (TAQ-10 PR 1, nginx upstream allowlist); the pending PR 3 will reference this entry for its rotation design.
