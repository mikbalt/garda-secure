---
status: Accepted
date: 2026-12-09
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-116 - Every migration ships a reversible down; CI enforces up -> down -> up (TAQ-37 Part 2)
- **Date:** 2026-12-09 - **Status:** Accepted (PR #136, merged). No migration.
- **Context.** Rollback across a migration already requires a `.down.sql` per D-097; the host-agent's `Rolling_Back` state
  (TAQ-37 Part 2, companion decisions) must execute them without human intervention when the irreversible horizon permits.
  The convention is honoured in-tree for migrations 001-021 but was not machine-checked.
- **Decision.** Every migration `<n>_<name>.up.sql` must have a sibling `<n>_<name>.down.sql`. The down's first lines declare
  a header `-- rollback: <lossy|clean>` and, when lossy, `-- loses: <columns/tables/triggers>`; an optional `-- notes:` line
  carries the runbook step the rollback needs. A new `migrations` job in `.github/workflows/ci-backend.yml` grep-checks the
  header on every down, then runs `go test -tags integration -run TestMigrationPair ./internal/integration/` against embedded
  Postgres 16: up every migration, down every migration in reverse, up again, and asserts the public-schema fingerprint
  (columns, constraints, indexes, functions, triggers, views, sequences) is byte-equal between the two ups.
- **Alternatives considered.**
  (a) **Review-only convention**: rejected - a single missing or broken down after the host-agent ships means a 3am rollback
  is a manual script again, defeating the automated `Rolling_Back` state.
  (b) **Shell to `pg_dump --schema-only`**: the design-note wording. Rejected for portability: the embedded Postgres runtime
  is extracted to a temp dir per test run, no stable `pg_dump` on PATH. Deterministic `pg_catalog`/`information_schema`
  queries give the same byte-equality guarantee without a binary on PATH.
- **Consequences.**
  - *Easier*: an automated rollback can trust each `.down.sql`; a missing header or sibling is a build error at PR time.
  - *Harder*: lossy-down migrations must label themselves; PR authors think about the rollback invariants at write time.
  - *Escape hatch*: a truly irreversible migration ships a sibling `<n>_<name>.no-down` (empty) and a DECISIONS entry
    explaining why. Expected frequency: never. The CI gate reads `.no-down` and skips. **Not implemented in this PR**:
    nothing in-tree needs it, and adding the branch without a real caller is dead code; wire it when the first truly
    irreversible migration appears.
- **References.** `backend/migrations/001_init_schema.down.sql` through `021_guard_deactivated_at.down.sql` (headers added),
  `backend/internal/integration/migrations_pair_test.go` (the pair test), `.github/workflows/ci-backend.yml` (`migrations` job).
- **Related.** D-097 (introduced the "run the down script" rollback rule), D-071 (why "restore pre-deploy dump" is unsafe), D-112 (owner choice that this gate pays for), D-114 (host-agent `Rolling_Back` is the consumer), D-115 (cosign keyless verify), D-117 (private GHCR token loader).
