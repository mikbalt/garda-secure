---
status: Accepted
date: 2026-12-08
supersedes: []
superseded_by: []
amends: [D-108]
amended_by: []
---
# D-109 - No employee ID numbers in any monthly recap (TAQ-25)
- **Date:** 2026-12-08 · **Status:** Accepted (owner). Supersedes the recap rule of D-108. No migration.
- The `monthly_recap` e-mail and WhatsApp text have no employee ID numbers for any site, with or without a client company.
  Recipients are plain addresses, so the server cannot tell a client from staff, and a client of an ungrouped site
  (for example `VENDOR_REALM` empty) would have received them.
- Unchanged: staff see IDs in the web and in CSV / XLSX exports; client users do not.
