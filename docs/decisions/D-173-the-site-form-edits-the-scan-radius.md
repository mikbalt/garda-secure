---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-173 - The site form edits the scan radius
- **Status.** accepted (2026-12-22, TAQ-133). No API change.
- **Context.** `config_json.scan_radius_m` (default 150, 0 to 5000, 0 turns the `gps_far` check off) could only be
  set through the API; the site form only carried the stored value over on save.
- **Decision.** `SiteModal` shows it with the other operational numbers, as "Scan radius (m)". Each number field
  has its own upper limit: 720 for the minute fields, 5000 for the radius, the same bounds the API checks. A site
  with no stored radius shows the API default 150.
- **Test.** `web/src/pages/settings/SiteModal.test.tsx` loads a stored radius, saves an edited one and refuses 5001.
