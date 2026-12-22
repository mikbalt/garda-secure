---
status: Superseded
date: 2026-12-16
supersedes: []
superseded_by: [D-190]
amends: []
amended_by: []
---
# D-136 - Payroll export: vendor templates, gated on the recap's totals (TAQ-33 PR 4)
- **Status.** accepted 2026-12-16.
- **Decision.** The payroll export engine renders templates with excelize/csv and gates every write on `CompareTotals` returning nil; the totals-invariant is the contract with payroll vendors. `GET /reports/payroll/export` renders into memory, reads the file back, sums every rupiah column (int64) and compares it with the totals the recap is sealed with. A difference is 500 `export_totals_mismatch` with the column and both sums; nothing is sent or recorded.
- **Templates.** `payroll_export_templates(id, client_id, name, format, column_mapping, is_bundled)`, migration 025. `column_mapping` is an array of `{our_field, their_column}` because its order is the column order. Bundled rows (Gadjian CSV, Talenta XLSX) have no client and are offered to all; a CHECK ties the two, so a client's template can never be visible to others by accident. The columns are defaults until a real sample file of each vendor arrives. They leave out "Hari Kerja / Working Days", which a recap line does not hold.
- **Names and employee IDs.** A recap line holds a guard's UUID only. The export adds the name and the employee ID (the NIK column); a guard without one gets an empty cell. Client users cannot export (D-109).
- **Audit.** Reuses `export_audit` (migration 015, TAQ-58), which gains the kind `payroll` and `template_id`; `detail` names the template. The rows show in the *Export audit* report. A payroll file is not signed, so that report shows no signing state for it.
- **Holidays.** `public_holidays` (SKB 3 Menteri 2026 and 2027, collective leave left out) and `client_holidays` (a name adds a day, an empty name opts out; the client's row wins) replace the fixed dates that D-134 kept in Go. A past month with a shift on a newly seeded holiday gets new holiday hours, and a new seal, the next time it is opened; a corrected month (D-135) does not change. Each new year needs a migration with its decree. `client_holidays` has no screen yet.
- **Alternatives considered.** A separate audit table - rejected: one list answers "what left the system". Comparing inside the renderer - rejected: reading the bytes back also catches faults in how cells are written.
- **References.** `backend/migrations/025_payroll_export.up.sql`, `backend/internal/payroll/export/`, `backend/internal/handler/payroll_export.go`, `.github/workflows/ci-e2e-stack.yml` (export on the real stack), D-133, D-134, D-135.
