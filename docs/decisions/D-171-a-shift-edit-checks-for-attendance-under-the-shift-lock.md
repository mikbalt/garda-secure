---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-171 - A shift edit checks for attendance under the shift's row lock
- **Status.** accepted (2026-12-22).
- **Context.** `PUT /shifts/:id` looked for attendance before its transaction, and read a database error as "none". A
  clock-in committing between that check and the `UPDATE` left an attended shift moved or given to another guard
  (TAQ-125). An `AND NOT EXISTS` in the `UPDATE` alone would not close it: the `UPDATE` takes a no-key lock that does
  not wait for the key-share lock an attendance insert takes on its shift, and a waiting `UPDATE` does not re-run its
  subquery.
- **Decision.** The edit's transaction first locks the shift row `FOR UPDATE` (`LockShift`, as a clock-in does), then
  looks for attendance; any error other than not found fails the request. Every attendance insert (clock-in, override,
  absent flag) key-share locks the shift through its foreign key, so it either committed before the check sees it or
  waits for the edit to commit.
- **Consequences.** The API is unchanged: an attended shift answers 409 `shift_has_attendance`. A shift edit and a
  clock-in of the same shift now wait for each other.
