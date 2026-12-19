---
status: Accepted
date: 2026-12-16
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-138 - Reports are shared through the WhatsApp app of the device, not an API (TAQ-65)
- **Status.** accepted 2026-12-16 (owner, 2026-12-07: no WhatsApp API for this).
- **Decision.** Every web report with a file has a *Share to WhatsApp* button, for the roles that see the page. A dialog warns about personal data first. Where the browser can share files (`navigator.canShare`), the file goes to its share sheet. Elsewhere the file is downloaded and `https://wa.me/?text=` opens with the report name, site and period. `wa.me` cannot attach a file, and the dialog says so. No link to a report is created.
- **File.** PDF where the report offers one, otherwise CSV. Chrome refuses `.xlsx` in `share()` although `canShare()` says yes, so an XLSX payroll template always takes the download path. Chrome also refuses a type with a parameter (`text/csv; charset=utf-8`), so the client keeps the bare type.
- **The file is fetched when the dialog opens**, because browsers allow a share sheet only within seconds of a click. A proof pack or payroll file is therefore recorded as exported (D-075, D-136) even when the user then cancels: it did leave the server.
- **Audit.** `POST /reports/share-audit` writes an `export_audit` row of kind `share_whatsapp` (migration 026) before anything is shared: no row, no share. The row says that the user confirmed a share, which report and which period. The browser does not tell which app or chat was chosen, or whether the message was sent. Client users share the reports they see, so this is one of the few writes they may make (allow-listed under D-141).
- **Not covered.** The scorecard and the export log have no file, so no button. The tablet app has no report pages, and its `device` role cannot read reports.
- **References.** `web/src/pages/reports/ShareButton.tsx`, `backend/internal/handler/share_audit.go`, `backend/migrations/026_share_audit.up.sql`.
