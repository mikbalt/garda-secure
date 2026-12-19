---
status: Accepted
date: 2026-12-09
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-115 - Release images: cosign keyless signatures + fail-closed verify by the host-agent (TAQ-37 Part 2)

- **Date:** 2026-12-09 · **Status:** Accepted (PR #138, merged). No migration.
- **Context.** TAQ-70 subsumed: installed hosts will pull images without the CD workflow's short-lived token in-session. Verification at pull time must be strong enough that a compromised registry alone does not deliver a backdoor.
- **Decision.** `cd-deploy.yml` adds a cosign sign-and-attest step for each of the three images (api, web, backup-offsite), using **keyless** GitHub Actions OIDC against Fulcio and Rekor. The host-agent runs `cosign verify` for each image against a compiled-in certificate-identity regex (`^https://github.com/mikbalt/garda-secure/\.github/workflows/cd-deploy\.yml@refs/tags/v.*$`) and OIDC issuer (`https://token.actions.githubusercontent.com`) before `docker compose up`. If any image fails to verify, the update transitions to `Failed_Verify` and never runs `up`. The existing `provenance: mode=max` and `sbom: true` attestations (`cd-deploy.yml` build steps) stay and are checked to exist.
- **Alternatives considered.** (a) **GPG-signed git tags**: rejected -- signs the commit, not the image; doesn't survive a compromised registry. (b) **Keyed cosign** (long-lived hardware-held key): kept as a documented fallback (design note SS9 TBD-1), but default is keyless because it eliminates key-custody as a failure mode and matches the owner's cadence (one developer, infrequent releases).
- **Consequences.**
  - *Easier*: a compromised registry alone cannot push a new release; forensics are automatic via Rekor.
  - *Harder*: Fulcio and Rekor must be reachable from each customer host at update time (Rekor is CDNed, but a strict-egress site needs an allow-list added to its firewall runbook).
- **References.** `.github/workflows/cd-deploy.yml` (cosign sign steps on tag push), `backend/cmd/garda-host-agent/verify.go` (keyless verify), `infra/scripts/deploy.sh:53-62` (digest verify today).
- **Related.** D-096 (installer trust), D-099 (status page), D-114 (agent executes the verify).
