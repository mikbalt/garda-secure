---
status: Accepted
date: 2026-12-19
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-149 - Client types are generated from the Go wire types, with a shared golden pair (TAQ-94, TAQ-104)
- **Status.** accepted (2026-12-19).
- **Context.** The tablet built request bodies as untyped maps and the web hand-wrote mirrors of Go models
  (`ClientOrg` had already lost `site_count`). Nothing failed when the two sides drifted.
- **Decision.** `backend/cmd/apigen` reads the compiled Go types through `reflect` (no new module, no annotations)
  and writes `mobile/lib/shared/models/wire.g.dart` from `internal/wire.Tablet` and `web/src/types/generated.ts`
  from an explicit root list. It refuses shapes it cannot express (`any`, custom JSON marshalling, non-string map
  keys, `,string`, duplicate type names). Tablet bodies are named structs in `internal/wire`; the handler decodes
  into them leniently and keeps its own validation, which stays the trust boundary. `TestGoldenContracts` pins each
  body's Go encoding in `testdata/api_contracts/<Type>{,.min}.json`; `mobile/test/api_contract_test.dart` checks
  each golden round-trips through the generated Dart class. CI runs `go run ./cmd/apigen -check`. The outbox still
  persists `Map<String, dynamic>`, so rows queued by older app versions send unchanged.
- **Consequences.** Adding a field to a wire type without regenerating fails CI; adding one without a golden value
  fails the Go test. A nil Go slice is typed `T[] | null` in TS. First step: `ClockInBody` and `ClientOrg`; the other
  tablet bodies and web types follow in later PRs.
- **References.** `backend/cmd/apigen`, `backend/internal/wire`, `backend/README.md` (Contracts),
  `.github/workflows/ci-backend.yml`.
