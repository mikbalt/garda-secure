# Release notes

What an operator or a user must know before a release is deployed. Newest first;
the CD workflow does not read this file.

## Next release: "Laporan Penggajian" becomes "Rekap jam kerja" (TAQ-144, TAQ-149, D-190)

- The payroll report, its *Gaji kotor* column, the admin correction, the Gadjian/Talenta export, the export
  templates, the payroll rules (*Pengaturan → Aturan penggajian*) and the monthly payroll seal are gone (owner
  decision). GARDA has no wage, so it no longer shows a salary; the overview loses its *Rekap gaji disegel* column.
- New in the menu: *Rekap jam kerja* (admin, supervisor, HR). Pick dates (up to 62 days), read every shift with its
  clock-in, clock-out and hours, and *Unduh CSV* for Excel. It works on sites without a client company.
- API: `/reports/payroll/monthly`, `/reports/payroll/export`, `/reports/payroll/override`,
  `/payroll/export-templates*` and `/payroll/rules*` answer 404; use `/reports/attendance/timesheet`.
  `/dashboard/sites` no longer has `last_sealed_month`.
- Migration 029 deletes the payroll rules, the admin corrections and the holiday calendars (its down brings the
  tables back empty). Past seals stay in the hash chain and still verify; export templates and export audit rows
  stay as history.

## Next release: the admin console denies the stack's own subnet (TAQ-124, D-165)

- `172.16.0.0/12` is no longer in the default `ADMIN_ALLOW_CIDRS`. If your admin LAN is inside `172.16.0.0/12` and
  your `.env` has no `ADMIN_ALLOW_CIDRS` line, set it explicitly (e.g. `ADMIN_ALLOW_CIDRS=172.20.0.0/16 127.0.0.1/32`)
  and run `make up`, or you lose access to the Keycloak console. The SSH tunnel still works.

## Next release: probes no longer count as API traffic (TAQ-107, D-163)

- The API no longer records `/health`, `/ready` and `/metrics` in its request metrics. Docker, Prometheus and the
  blackbox exporter call them every 15 s, so they are not user traffic.
- *Overview → API*: Requests per second, Latency p50/p95/p99, 5xx ratio and Slowest routes now show user traffic
  only. Expect fewer requests per second, and on a quiet server higher latency percentiles, because fast probe
  answers no longer pull them down. `APILatencyHigh` can now fire where it did not before. It measures what users see.
- A failing `/health` (503) no longer shows in the 5xx ratio. `APIDown` and `PublicEndpointDown` still report it.
- *SLO error budget (30 d)*: for up to 30 days after the deploy, the API panel still includes the probe requests
  recorded before the deploy (Prometheus keeps 30 days). During the first 6 hours the burn-rate alerts do too. Both
  settle on their own; nothing to do.
- If you built your own Grafana panels or alerts on `sp:http_requests:rate*` or `sp:http_errors:rate*`, switch them
  to `sp:http_errors:ratio_rate*`. The SLO targets are now the `sp:slo_error_budget:ratio` series.

## Next release: the backend owns its default settings (TAQ-106, D-152)

- `infra/.env.example` now lists backend tunables (rate limits, retention, token lifetimes, pool
  size, log level, ...) as commented `# NAME=default` lines. New servers follow the defaults of the
  release they run; nothing changes for them today.
- **Existing servers keep frozen defaults.** Their `.env` was copied from the old file, so it has
  active lines such as `RATE_LIMIT_SOS_PER_MIN=5` that pin today's value: a later release that changes
  a default will not reach them. To follow the backend default, delete the line (or put `# ` in
  front of it) and run `make up`. Keep the lines you set on purpose. `TRUSTED_PROXIES=${SP_DOCKER_SUBNET}`
  can go too: compose now passes `SP_DOCKER_SUBNET` itself.
- No value changes on deploy. `docker-compose.app.yml` no longer repeats these defaults; where `.env`
  has no line, the backend default is the value the compose fallback gave before. One fix: with a
  custom `SP_DOCKER_SUBNET` and no `TRUSTED_PROXIES` line, the API now trusts that subnet instead of
  172.28.0.0/24. Keep `BACKUP_TZ`, `MINIO_BUCKET_*`, `MINIO_PUBLIC_USE_SSL` and `SP_DOCKER_SUBNET`
  active: other services read them too.

## Next release: client users can download the proof pack (D-143)

- **Client users get *Reports > Proof pack*** for their own sites, for every month that has started,
  also when the month is not final or the chain check failed. The PDF and the page then say so in a
  banner; a failed check tells them to contact you. Look at the packs of your sites before the deploy.
- Their PDF has guard names and counts but no warning-flag totals. The kept copy, the export bundle
  and the export log stay with admin and supervisor, so send a client the bundle when they want to
  check a pack with `garda-verify`. Each client download is a row in the export log.

## Next release: client companies can have their own brand (TAQ-26, D-140, migration 027)

- With `VENDOR_REALM` set, an unrestricted vendor admin can give a client company a name, colour and
  logo in *Settings → Client companies → Branding*. Its users see it in the menu, and the incident
  report as PDF, single-incident PDFs and proof packs about its locations carry it. Proof packs already kept do not change.
- With `VENDOR_REALM` empty nothing is branded, and *Settings → Client companies*, which only said it
  was not enabled, is no longer shown.

## Next release: one page with every location (TAQ-31, D-142)

- Admins and supervisors with more than one location get *All locations* in the menu: open
  incidents, missed patrols and absent guards of every location they may see, the worst first.
  Client users and HR do not get it. No migration and nothing to configure.

## Next release: share reports to WhatsApp (TAQ-65, D-138, migration 026)

- Web report pages with a file get *Share to WhatsApp*, for the roles that see the page. A dialog
  warns about personal data first. Where the browser can share files the report goes to its share
  sheet; elsewhere it is downloaded and `wa.me` opens with the report name, and the file must be
  attached by hand. No API key and nothing to configure.
- Each share is a row in the export log (kind `share_whatsapp`), written before anything is shared.
  A proof pack or payroll file counts as exported once the dialog opens, even if the user cancels.

## Next release: client users no longer see vendor-internal fields (D-141)

- **Client users lose fields they see today**, on screen, through the API and in exports: warning
  flags, tablet IDs, the reason of an attendance correction and whether a record waits for review,
  who amended an incident and why, the site's Keycloak realm and settings, and the counts of open
  SOS alerts, defects and reviews. They still see that a record was amended, what changed and when.
  Tell clients who use these before the deploy. Staff and tablets see what they saw before.
- **Opening the scorecard no longer seals a payroll month.** A month is sealed when the monthly
  recap is sent or when staff open the payroll report. A site without a recipient for the monthly
  recap is sealed only by the payroll report: open it once for each month that needs a seal.

## Next release: tablet push can be switched on (TAQ-9)

- Tablet push over Firebase (FCM) was already built; it stays off until the server has a service
  account key in `FCM_CREDENTIALS_FILE`. The API and the worker now log one INFO line at start when
  it is off. Setup and a test message to one tablet: *Enabling push (FCM)* in
  [docs/ops/README.md](ops/README.md). No migration.
- FCM messages pass Google's servers readable (guard and site names): name Google as a processor in
  the privacy notice, or keep tablet push off.

## Next release: payroll rules and export (TAQ-33, D-133 to D-137, migrations 022 to 025)

- Admins set per-client payroll rules (overtime, night differential, holiday multiplier, shift
  allowance) in *Settings → Payroll rules*, with site and guard-group overrides. With no rules,
  built-in defaults apply.
- *Payroll Report* in the menu shows a month's recap for admin, supervisor and HR. Each ended month is sealed
  in the site's hash chain; an admin can correct a sealed month with a reason, and the correction
  stays until the next one. Client users see no pay figures.
- The month exports as a Gadjian CSV or Talenta XLSX, or a client's own template (*Settings →
  Payroll rules → Export templates*). A file that does not add up to the sealed totals is refused
  (`export_totals_mismatch`). Each export is a row in the export log.
- Public holidays for 2026 and 2027 are seeded; each new year needs a migration. Client-specific
  holidays (`client_holidays`) have no screen yet. The bundled column layouts are defaults until a
  real sample file from each vendor is checked.

## Next release: SOS during a shift survives a deactivation (TAQ-66, migration 021)

- Deactivating a guard no longer cuts off their SOS for shifts that **start no later than 24 hours
  after the deactivation** (running, back-to-back, later the same day, also at another location), or
  while they are clocked in. During such a shift they stay on that site's tablet lock screen,
  without a PIN; sign-in and all other records are refused as before. No tablet update is needed.
- **Not covered:** shifts starting later than that, and a tablet that has been offline since before
  the shift's clock window opened (it may have no name to press).
- **If they were clocked in, close their attendance by hand once they have left the post**
  (*Correct attendance*, with a clock-out time). Closing it earlier can remove their SOS. An online
  tablet signs them out within about a minute, so they usually cannot clock out themselves.
- Templates stop generating shifts for a deactivated guard. Editing or deleting such a template
  keeps the shifts inside the 24 hours and removes the later ones. Shifts in the schedule are not
  flagged absent: give the post to someone else.

## Next release: client companies and client logins (TAQ-25)

- **With `VENDOR_REALM` set, vendor staff see every client from the moment of the deploy.**
  `admin`, `supervisor` and `hr` of the vendor realm see the sites, guards, tablets,
  records and exports of **every** realm and get their pushes (SOS and incidents
  included); admins also read the audit log of every realm. Check who holds those roles
  in the vendor realm before the deploy, and narrow a person with their `sites`
  (docs/ops/client-companies.md *Vendor staff see every client*). Nothing changes with `VENDOR_REALM` empty.
- **Remove vendor staff through *Users* in the web**, not only in the Keycloak console:
  after a console-only change they can keep getting every client's pushes for 30 days.
- **Every existing client user must set up an authenticator app.** This covers every
  `client-readonly` account in every realm, not only new ones. At their next sign-in
  after the deploy they are asked to scan a QR code, and they cannot get in without
  it. Tell them before the deploy. A browser that is already signed in keeps working
  until its session ends (30 minutes idle, 10 hours at most).
- **Client users no longer see employee ID numbers**: not on screen, and not in CSV or
  Excel exports.
- **The monthly recap e-mail and WhatsApp text no longer carry employee ID numbers, for
  any site and any recipient**, with or without a client company. Tell whoever matches
  the recap to payroll: staff still get the IDs on screen and in the CSV / Excel export
  of *Reports*.
- With `VENDOR_REALM` set, a `client-readonly` user of the vendor realm must belong
  to a client company. Existing ones without one keep only the sites listed on
  their account (none listed: they see nothing). See docs/ops/client-companies.md, *Client users*.
- Client users are created and changed through the API until the web screens ship.
- Guard names and attendance now go to a third party. Whether UU PDP allows that for
  each client is **the owner's check**, not something the software decides.
- Before rolling back to an older release, run `sh scripts/client-rollback-check.sh`
  (docs/ops/releases.md, step 0).
