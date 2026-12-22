---
status: Accepted
date: 2026-12-22
supersedes: [D-133, D-134, D-135, D-136, D-137, D-147]
superseded_by: []
amends: []
amended_by: []
---
# D-190 - Payroll stops at hours: the payroll report becomes the "Rekap jam kerja" CSV
- **Status.** accepted (2026-12-22, TAQ-144, TAQ-149; rules and seal removed by owner decision, item 286,
  2026-12-23). Breaking API change; migration 029.
- **Context.** The owner decided payroll stops at hours: GARDA has no wage, so the "Gaji kotor" column was the
  allowance under another name (`compute.go` set `GrossRupiah = AllowanceRupiah`), a wrong salary on screen.
  "Laporan Penggajian" also refused every site without a client company (`400 site_without_client`), which is
  every site of a default install. A real wage model is a later phase.
- **Decision.**
  - `gross_rupiah` and the whole payroll computation go. The owner decided (item 286) that the payroll rules
    and the monthly payroll seal go too: GARDA keeps the time-tracking data and the timesheet CSV, nothing more.
  - The payroll report page, its nav entry and route go, with every API it alone used:
    `GET /reports/payroll/monthly`, `GET /reports/payroll/export`, `POST /reports/payroll/override` and the
    five `/payroll/export-templates` routes now answer 404. Admin overrides (D-135), the vendor export and its
    templates (D-136, D-137) go.
  - Payroll rules (D-133, D-147) go: the rules engine (`internal/payroll`), per-client rule rows, the holiday
    calendars it read, `GET/POST /payroll/rules` and `PUT/DELETE /payroll/rules/:id` (now 404), and the
    *Aturan penggajian* settings tab.
  - The monthly payroll seal (D-134) goes: the monthly scorecard job no longer closes payroll months, nothing
    appends `payroll_close` chain entries, and `last_sealed_month` leaves `GET /dashboard/sites` and the
    overview page. It is not kept as an attendance lock.
  - New: `GET /reports/attendance/timesheet?site_id=&from=&to=` (admin, supervisor, hr; ≤ 62 days) answers
    every shift of the period as `/attendance/daily` rows, with the site's time zone. It needs no client company.
  - The web page "Rekap jam kerja" (`/reports/timesheet`, cap `readTimesheet`) lists those shifts and writes the
    CSV in the browser, so the demo build runs the same code: header
    `pegawai;tanggal;jam_masuk;jam_keluar;jam_kerja;catatan`, `;` delimiter, CRLF, UTF-8 with BOM, `DD/MM/YYYY`,
    `HH:mm` in the site's time zone, `jam_kerja` as decimal hours with a comma (`8,5`). One line per shift,
    sorted by guard then shift start; the date is the site-local day the shift starts (D-013). Fields holding
    `;`, `"` or a line break are quoted; a text starting with `= + - @` gets a leading `'` (formula safety, as
    `export.SafeText`). `catatan` is Indonesian whatever the UI language: Tidak hadir, Terlambat N menit,
    Belum absen masuk, Belum absen pulang, Pulang cepat N menit, Koreksi admin: <alasan>.
  - Migration 029 drops `payroll_rules`, `payroll_overrides`, `public_holidays` and `client_holidays`; its
    down recreates them empty. `record_chain_kind_check` stops accepting `payroll_close` (`NOT VALID`, so past
    entries stay; record_chain rows are never updated).
  - Kept for the audit chain: past `payroll_close` entries are not rewritten or deleted. `recap_runs` and the
    `payroll_close` branches of the SQL functions `chain_record_hash`, `chain_record_canonical` and
    `chain_record_site` (migration 023) stay, so the chain verifier and the proof pack still verify old seals.
    Also kept as history: `payroll_export_templates`, `export_audit.template_id` and `export_audit` rows of
    kind `payroll`.
- **Test.** `web/src/pages/reports/timesheet/csv.test.ts` (header, format, escaping, BOM);
  `backend/internal/integration/timesheet_test.go` (the payroll report, template and rule routes 404; the
  timesheet's rows, day boundary in the site zone, range check and client refusal); `scorecard_test.go` (the
  monthly job seals nothing); `overview_test.go` (no `last_sealed_month`); `migrations_pair_test.go` (029
  up, down, up).
