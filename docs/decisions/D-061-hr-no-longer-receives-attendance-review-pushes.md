---
status: Accepted
date: 2026-11-18
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-061 — HR no longer receives `attendance_review` pushes
The review queue (`/attendance?tab=review`, `reviewAttendance`) is admin/supervisor only, so the push linked to a page HR cannot open (#40). HR is dropped from the `attendance_review` default audience; HR keeps `absent` and `late_clock_in`. Supersedes the HR default of D-007's push matrix.
