---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-045 — Exports and paging (F5)
- **Date:** 2026-10-12 · **Status:** Accepted
- `format=csv|xlsx` on every report; server-side PDF for the incident log and
  incident detail (DejaVu fonts embedded). Limits 50 000 rows (CSV/XLSX) and
  2 000 (PDF) → 400 `export_too_large`; never silent truncation. Paged lists
  return `X-Total-Count` / `X-Truncated`.
