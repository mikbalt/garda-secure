---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-177 - docs/api.md names the shift_has_attendance code
- **Status.** accepted (2026-12-22).
- **Context.** `PUT /shifts/:id` and `DELETE /shifts/:id` answer 409 `shift_has_attendance` for an attended shift
  (`handler/shifts.go`, D-171), but `docs/api.md` said only "409 if attendance exists", so a client could not tell it
  from 409 `shift_overlap` by reading the contract (TAQ-141).
- **Decision.** The two rows name the code, the way other 409s in that file do. No repo test reads `docs/api.md`
  against the handlers, so the handler code is the check.
- **Consequences.** Documentation only; the API is unchanged.
