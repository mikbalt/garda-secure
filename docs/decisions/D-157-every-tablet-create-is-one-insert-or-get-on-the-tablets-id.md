---
status: Accepted
date: 2026-12-19
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-157 - Every tablet create is one insert-or-get on the tablet's id (TAQ-77)
- **Status.** accepted (2026-12-19).
- **Decision.** The seven tablet creates (clock-in, patrol session, checkpoint scan, incident, defect, visitor, SOS) write
  through `repository.insertOrGet`: `INSERT ... ON CONFLICT (id) DO NOTHING RETURNING ...`, and on no row the get of the
  row stored under the tablet's id. A retry, or a parallel write that lost the race, gets the original row and
  `created=false` (200 instead of 201). No SELECT before the INSERT. The key is each table's `id UUID PRIMARY KEY`, so no
  migration. A new tablet create uses the helper.
- **Clock-in.** It still resolves the shift, locks it and reads the shift's record first: a shift record that is the
  retried id is the replay; an absent mark is converted (D-007); any other record is `409 already_clocked_in`. The lookup by
  id before the shift is resolved stays, so a retry after the shift changed is not re-evaluated. The insert itself is
  insert-or-get, so the same id racing on two shifts returns the stored record instead of a unique-violation 409.
- **Not changed.** Response bodies and status codes, error paths, notifications. Media uploads stay storage-level
  (conditional put, then stat and compare the hash); clock-out, session end and visitor exit update an existing row.
- **References.** `backend/internal/repository/idempotent.go`, `backend/internal/service/attendance.go`,
  `backend/internal/integration/idempotent_retry_test.go`.
