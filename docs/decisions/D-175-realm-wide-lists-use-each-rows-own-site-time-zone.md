---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-175 - Realm-wide lists use each row's own site time zone
- **Status.** accepted (2026-12-22, TAQ-132). No API change.
- **Context.** The delivery log and the audit log list rows of every site of the realm, but formatted every time
  in the selected site's zone (D-013 says a time shows in its site's zone).
- **Decision.** A delivery shows in the zone of its `site_id`. Audit rows carry no site (D-092), so a row shows
  in the zone of the site it is about when it names one: `resource_type` `sites` with its `resource_id`, or a
  `site_id` in its `after` or `summary`. Any other row, and the day filter, use the selected site's zone; the note
  under the audit filters says so.
- **Test.** `web/src/pages/rowTimeZone.test.tsx` renders both lists with a Jakarta and a Jayapura site.
