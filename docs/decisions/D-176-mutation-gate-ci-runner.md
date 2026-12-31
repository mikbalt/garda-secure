---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-176 - Mutation gate: CI applies a PR's mutation patches and requires the tests to fail
- **Status.** accepted (2026-12-22), approved by the CEO (msg_03c34d2190d0, item 276).
- **Context.** Audit tickets add tests that should guard one invariant, but nothing proves the test fails when the
  invariant breaks.
- **Decision.** A PR may ship up to four one-hunk patches in `tests/mutations/<TAQ-n>/`, each with a
  `# target:` command and an optional `# expect:` string. The `Mutation gate` job in ci-text.yml (the workflow
  that sees every PR) applies each patch, requires the target to fail and restores the tree. It is advisory
  through 2027-01-05 and required after, switched by date in the workflow, with labels
  `mutation-gate-advisory` / `mutation-gate-required`. It only gates branches that contain
  `tests/mutations/.enforce-from-sha`, so the waves in flight (TAQ-119/120/123/125/131/132/133) are not
  retrofitted. Format and rules: [docs/mutation-gate.md](../mutation-gate.md).
- **Consequences.** Every PR needs a `TAQ-<n>` in its branch name or body once the marker is in its branch,
  except PRs by `dependabot[bot]` or `renovate[bot]` (allowlist by login); with no patch folder the job passes. Targets are Go tests until the job installs
  other toolchains. Out of scope: go-mutesting or Stryker, badges beyond the job log.
