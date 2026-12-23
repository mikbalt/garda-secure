---
status: Superseded
date: 2026-12-16
supersedes: []
superseded_by: [D-190]
amends: []
amended_by: []
---
# D-137 - Payroll export templates: bundled rows are read-only, clients keep their own (TAQ-33 PR 5)
- **Status.** accepted 2026-12-16.
- **Decision.** Payroll export templates: bundled rows are read-only in the UI and the server; client templates are per-client admin-editable; delete respects the `export_audit` FK. `POST`, `PUT`, `DELETE` and `GET /payroll/export-templates[/:id]` are for admins who may see a site of the client. Changing a bundled row is 403 `bundled_template_readonly`; the screen offers *Clone* on it instead. Client and format are fixed at creation.
- **Columns.** `column_mapping` stays the ordered array of D-136, not an object keyed by field: JSONB does not keep the order of keys, and the order is the column order of the file. A mapping is refused (400 `template_columns_invalid`) when it is empty, names an unknown field, or repeats a field or a column name.
- **Delete.** A template that a file was exported with cannot be deleted (409 `template_in_use`), because the export audit names it and is append-only. The database refuses it (`ON DELETE RESTRICT`), so a concurrent export cannot slip past a check. A template can still be renamed afterwards: the audit row holds the name used at the time.
- **Web.** *Settings → Payroll rules → Export templates*. In the editor an empty column name leaves the field out of the file. A clone keeps the order of the template it came from; fields added to it follow at the end. Columns cannot be reordered on screen yet.
- **References.** `backend/internal/handler/payroll_template.go`, `CheckMapping` in `backend/internal/payroll/export/types.go`, `web/src/pages/settings/payroll/`, `.github/workflows/ci-e2e-stack.yml`, D-136, D-133.
