# Product audit: would Pak Agus buy GARDA?

Architect, 2026-12-22. Written against `init` at `9cba303`.

**Buyer.** Pak Agus owns a security firm with 5–50 guards across 1–10 client sites. He has an Android
phone and a laptop. He uses WhatsApp and Excel. He does not read code, run Docker or know what Keycloak is.
He wants four things:

1. His guards are patrolling.
2. He can prove it to his clients.
3. His payroll is right.
4. When something goes wrong, his phone tells him.

**Method, and its limits.**

- **No full stack run.** This machine has no Docker and no WSL, so I could not run `make up` or `install.sh`. The install
  friction below comes from reading `install.sh`, `infra/Makefile`, `infra/scripts/`, `docs/ops/`,
  `docs/tls-ca.md` and the Keycloak realm template, step by step. Times marked "est." are my estimates.
  QA's smoke tour has the timings from a real run.
- **Web, measured.** I ran the web app in demo mode (`npm run dev:demo`, which needs no backend). I took screenshots of
  every route under all 5 roles. Starting from "Mulai dari kosong" (start empty), I drove the setup wizard with
  Playwright and counted fields and clicks.
- **Mobile, from source.** Read only (`mobile/lib`, `mobile/lib/l10n/strings.dart`). It has no demo mode.

---

## Executive summary

Ranked by how likely each finding is to stop Pak Agus from buying.

1. **He cannot get it running, and he can't reach it from his sites.**
   - GARDA is self-hosted only. Installing it needs an Ubuntu 24.04 server (4–8 GB RAM), a DNS name, a per-customer
     GHCR token, a private TLS certificate authority installed on every PC, and SSH tunnels to see monitoring.
   - His guards work at client sites spread across a city. Their tablets must reach a server in his office over the
     internet, so he also needs port forwarding.
   - Managed hosting (TAQ-38) is still only "proposed".
   - Without a hosted option there is no sale. Everything else on this list is second.
2. **Connecting a tablet takes about 9 steps across two devices.**
   - On the web: create a "tablet account".
   - On the tablet: sideload an APK from a GitHub release, type a server address, type a "Kode organisasi" such as
     `securepatrol-client1` (a Keycloak realm name), then a username and a password.
   - Wait for approval, then approve it on the web and pick its site.
   - If one of these steps fails, he quits.
3. **The payroll screen shows a wrong salary.**
   - The "GAJI KOTOR (RP)" column (gross pay) equals the allowance alone. The demo shows 160 hours worked and
     Rp 500.000 gross.
   - This is how the code works: `backend/internal/payroll/compute.go:104` sets `GrossRupiah = AllowanceRupiah`.
     No wage rate exists anywhere (D-134 says so).
   - One wrong salary figure makes him distrust every other number in the product.
4. **Nothing reaches his phone by default.**
   - There is no owner mobile app.
   - SOS can reach his phone three ways, and each has a catch:
     - WhatsApp, which needs a Meta WhatsApp Business Cloud API account (business verification and approved templates).
     - Firebase push, which needs a key the operator adds.
     - Browser push, which he has to opt into.
   - Out of the box, an SOS reaches only an open browser tab.
5. **His first screen on a real install is an English Keycloak page.**
   - First comes the stock English sign-in page, then a forced "Mobile Authenticator Setup" (TOTP) page.
   - The realm template has no Indonesian locale and no custom theme.
   - His clients' read-only users must set up an authenticator app too (TAQ-25).
6. **It is built for an enterprise ops centre, not a 20-guard firm.**
   - Admins get 14 menu items, 9 reports, 5 roles, 12 settings sections, fraud signals, an audit log, hash chains,
     client companies and a platform operator.
   - Pak Agus is admin, HR and operator all at once, and needs about 6 screens.
7. **The proof pack is the best feature, but it is aimed at an auditor, not a client.**
   - It is a signed monthly PDF, and that is what makes GARDA different.
   - But it leads with the chain hash and the signature. His client wants "98% of patrols on time, 2 incidents, all
     handled", sent automatically on the 1st of the month.
8. **There are two onboarding flows that disagree.**
   - The welcome page and the Setup guide list 6 steps, in this order: site, guards, shifts, route and QR, tablet,
     alerts.
   - The wizard has 7 steps, in a different order: client, site, route, guard, tablet, QR, test patrol.
   - "Mulai dari kosong" (start empty) still shows two sample tablet accounts.
9. **Jargon leaks through good Indonesian.**
   - Indonesian is the default, and a parity test keeps the two languages in sync. That part is excellent.
   - But the UI still says "SLA", "checkpoint" and "Kode organisasi `securepatrol-client1`".
   - The site form has a free-text time zone field ("Asia/Jakarta").
   - The guard form has a "Keycloak user ID" field, and the tablet setup has "Alamat login (Keycloak)".
   - **"NIK"** is used for employee number. To every Indonesian, NIK is the KTP national ID number.
10. **Keep: the daily web experience is good.**
    - The "Hari ini" (Today) page answers "what needs me now?".
    - The SOS banner has a running timer and a big "Tanggapi" (respond) button.
    - The client's read-only view is clean.
    - Once GARDA is running, the product holds up. Getting it running is what fails.

---

## First-run friction log

### A. Install the server (real stack; read from scripts, not run)

| # | Step | Est. time | What confuses Pak Agus |
|---|---|---|---|
| 1 | Get an Ubuntu 24.04 server (4 GB RAM minimum, 8 GB recommended, 40 GB disk) | days, or a hired IT person | He has a laptop. "Server" means hiring someone. |
| 2 | Get a DNS name, or a fixed public IP, that tablets at remote sites can reach | 1 day + ISP | Office internet in Indonesia often has no fixed IP and sits behind CGNAT, so it can't be reached from outside. Port forwarding 80/443/9443 is out of his reach. |
| 3 | Get a per-customer **GHCR token** (`--ghcr-token`) from the vendor | waiting on the vendor | "GHCR read:packages PAT" means nothing to him. |
| 4 | `curl … install.sh \| sudo sh -s -- --ref … --host … --ghcr-token …` | 15–30 min est. (pulls images, generates env, certs, Keycloak) | A terminal. Three flags. A release tag (one exists: `quick-fix-2026-12-22`). |
| 5 | Mount an off-site disk or NAS (`--offsite`) | optional; skipped | "restic", "off-site". |
| 6 | Install `securepatrol-ca.crt` as a **Trusted Root CA** on every office PC (`docs/tls-ca.md`: 7 clicks on Windows) | 5 min per PC | The browser shows a security warning until he does. He will either ignore the warning or think he's been hacked. |
| 7 | Open `https://<host>` and land on Keycloak's English sign-in page | — | "Keycloak". English. |
| 8 | First sign-in: forced authenticator app setup (TOTP) | 5–10 min | Install Google Authenticator, scan a QR code, type 6 digits, all in English. |
| 9 | The monitoring the "operator guide" promises (Grafana) needs `ssh -L 3001:…` | never | This guide is meant for non-developers, and it asks for an SSH tunnel. |

**Total before the first screen: one to several days, plus a technician.** Being hosted removes rows 1–6 and 9 entirely.

### B. Web demo (measured)

| Step | Measured | Notes |
|---|---|---|
| `npm ci` in `web/` | 43 s | Fine for a salesperson. Not his path. |
| `vite --mode demo` ready | 0.5 s | |
| First screen ("Mulai dari kosong") | — | "Selamat datang di GARDA … Sekitar 15 menit" ("Welcome to GARDA … about 15 minutes"), a 6-step list and one button. **Clear.** |

### C. Setup wizard, empty org to test patrol (measured in demo)

| Wizard step | Actions | Fields shown (required) | Confusion |
|---|---|---|---|
| 1. Perusahaan klien (client company) | type + click, or "Lanjutkan tanpa…" (continue without) | 1 (0) | Fine. It is the right first question for a vendor. |
| 2. Lokasi (site) | Buat lokasi → name → Simpan: 3 | **12 (8)**, 7 pre-filled | The time zone is free text ("Asia/Jakarta"). "ID klien" (client ID) and "Perusahaan klien" (client company) look like the same thing. Six minute-settings plus a scan radius sit on the first form, so the form looks long, even though the defaults are fine. |
| 3. Rute patroli (patrol route) | Buat rute → name → Tambah titik ×N → name each → Buat rute: 4 + 2N | 1 + 3 per checkpoint | Each checkpoint row has a "Kode QR" box. It is optional and fills itself in, but it looks like he must type something. "SLA" is unexplained jargon. The note says "posisi GPS tiap checkpoint dipelajari… (setelah 5 scan oleh minimal 2 satpam)" (each checkpoint's GPS position is learned after 5 scans by at least 2 guards): true, but more than he needs to read. |
| 4. Satpam dan PIN (guard and PIN) | Tambah satpam → name → submit → PIN ×2 → Simpan PIN: 6 | 5 (4), then 2 (2) | "NIK (opsional)" reads as the KTP national ID number. There is no **phone number** field, so there is no WhatsApp link to the guard. Simple PINs are rejected, which is good. |
| 5. Tablet pos jaga (post tablet) | create a tablet account → see its username and password → go to the tablet (section D) → come back → Setujui (approve) → pick a site | — | This is where he gives up. It needs two devices and two places, and he has to type a password from the screen onto a tablet. |
| 6. Cetak kode QR (print QR codes) | opens the QR sheet → browser print | — | Print-only (`window.print()`). There is no PDF to send to a print shop or forward on WhatsApp. The laminating advice is good. |
| 7. Patroli uji coba (test patrol) | done on the tablet; the web updates by itself | — | It's a good closing step. |

**Web clicks to a printed QR sheet: about 25 actions, 6 forms. Acceptable, if the tablet step is fixed.**

### D. Tablet (from source)

1. Install the APK. It is not on the Play Store; it is a sideloaded file from the CI release (`docs/ops/tablets.md`). Android
   warns "install unknown apps".
2. On "Hubungkan tablet ke server" (connect the tablet to the server): type the "Alamat server" (server address) and the
   "Kode organisasi" (organisation code, example `securepatrol-client1`). Optionally there is also "Alamat login
   (Keycloak)" (login address).
3. On "Masuk" (sign in): type the tablet account username (`device-pos-…`) and its password.
4. "Menunggu persetujuan" (waiting for approval): the tablet polls every 10 s, and someone has to approve it on the web.
5. The lock screen appears. The guard taps his name and enters his PIN. SOS works by holding the button (no PIN needed).
6. Patrol: pick a route, then the full-screen scanner opens. "Hold the tablet about 20 cm from the QR code."
   Damaged QR → choose the checkpoint by hand and take a required photo. **This part is good.**

**Estimated time from unboxing the tablet to the first scan: 20–40 min with help. Without help: likely never.**

### E. First SOS (from source and demo)

- **Tablet:** hold for 2 s (a ring fills). It attaches GPS and shows a banner until the server confirms.
- **Web:** a red banner on every page shows "{nama} menekan SOS" ({name} pressed SOS), a running timer (`12:01`),
  "Buka peta" (open map) and "Tanggapi" (respond). It beeps and the tab title flashes. **Strong.**
- **Pak Agus's phone:** nothing, unless the WhatsApp Business API or Firebase is configured, or he opted into browser
  push. **This is the gap.**

### F. Proof pack and monthly report

- Laporan → Paket bukti (Reports → proof pack) gives a signed PDF per site per month. Client users get only this.
- The share action is "Bagikan ke WhatsApp" (share to WhatsApp) from the browser. That's good.
- Missing:
  - automatic monthly sending to the client;
  - a cover page in client language ("Ringkasan layanan Desember", December service summary);
  - photos of the incidents.

### G. Payroll

- "Laporan Penggajian" (payroll report) shows base, overtime, night and holiday hours, then allowance and "gaji kotor"
  (gross pay). The gross is wrong, as finding 3 explains.
- Exports go to Gadjian CSV and Talenta XLSX. Fine if he uses those. Most 20-guard firms use Excel.
- Payroll rules (overtime, night shift, allowance) live under **Pengaturan → NOTIFIKASI** (Settings → notifications),
  which is the wrong group.

---

## Feature inventory

Verdicts: **keep**, **simplify**, **flag** (hide behind a setting, off by default for small firms), **kill**.

### Web, navigation

| Screen | What it is for | Verdict | Reason |
|---|---|---|---|
| Hari ini (Today, `/`) | What needs me now, and today's numbers | **keep** | The best screen in the product. |
| Semua lokasi (all sites, `/overview`) | Every site ranked worst first | **simplify** | Fold into "Hari ini" as a site list when there are 2 or more sites. One home, not two. |
| Patroli (patrol): Live, History, Routes | Running patrols, past rounds, route editor | **keep** | This is the core. Rename "Rute" to "Titik & rute patroli" (checkpoints and patrol routes). |
| Patroli → floor plan view ("Denah") | Plot checkpoints on a site plan | **flag** | Nice in a demo. A 1-site firm won't upload a floor plan. |
| Patroli → route schedule ("Jadwal" tab) | Scheduled patrols with SLA | **simplify** | Keep "patrol every N hours". Drop per-checkpoint SLA minutes from the default form. |
| Insiden (incidents) | Guard-filed incidents | **keep** | Core. |
| Insiden → SOS tab | 30-day SOS history and response times | **keep** | Proves response time to clients. |
| Insiden → Kerusakan (defects board) | Broken lamp, gate, CCTV | **flag** | Facility management, not security. Clients ask for it rarely. |
| Insiden → Tamu (visitors) | Visitor in and out log | **flag** | Real need at some sites (offices). Make it a per-site switch. |
| Kehadiran (attendance): Daily, Review | Clock-in and out with selfie, admin corrections | **keep** | Core, and it feeds payroll. |
| Sinyal kecurangan (fraud signals, `/flags`) | 9 kinds of suspicious records | **kill as a page** | Show a small "⚠ janggal" (odd) badge on the record itself, and count it in the monthly summary. A whole page of "QR tanpa tanda tangan" (unsigned QR) and "Jam tablet lebih cepat" (tablet clock fast) is for an analyst. |
| Jadwal (schedules): weekly roster, shift patterns | Who works when | **keep** | Needed for absent alerts and payroll. Fold "One-off shift" into the roster grid (click a cell). |
| Satpam (guards) | Guards and PINs | **keep** | Add a phone number. Rename "NIK" to "No. karyawan" (employee number). Remove "Keycloak user ID". |
| Laporan (reports): 9 cards | Report catalog | **simplify** | Cut to 3: **Laporan bulanan klien** (the proof pack), **Kehadiran & jam kerja** (attendance and hours), **Insiden**. See the kill list. |
| Laporan Penggajian (payroll) | Monthly hours and allowances | **simplify** | Fix the gross, or remove it. Merge with the monthly attendance recap; today they are two near-copies. |
| Panduan pengaturan (setup guide, `/setup`) | 6-step checklist | **kill** | Keep one onboarding: the wizard. |
| Pengaturan terpandu (wizard, `/setup/wizard`) | 7-step wizard to a test patrol | **keep** | Make it the only onboarding, and redo the tablet step (pairing QR). |
| Pengaturan (settings) | See next table | **simplify** | |
| Pengguna & akses (users and access) | Staff users, roles, site scope, OTP reset | **simplify** | Pak Agus adds one supervisor and one client user. 5 roles become 3 (see breaking changes). |
| Log audit (audit log) | Who changed what | **flag** | Keep the data. Hide the page by default, and show it from a record's "Riwayat" (history). |
| Notifikasi push (user menu) | Browser push on this device | **simplify** | One "Kirim SOS ke HP saya" (send SOS to my phone) step in onboarding, not a settings page. |

### Web, Settings sections

| Section | Verdict | Reason |
|---|---|---|
| Lokasi (sites) | **simplify** | Name, address and a time zone dropdown (WIB/WITA/WIT, 3 options). Move the 6 attendance minute-settings and the scan radius behind "Lanjutan" (advanced). |
| Perusahaan klien (client companies) | **keep** | Pak Agus serves several clients, and this is how reports are grouped. |
| Tablet | **simplify** | Replace "tablet account + password + approve" with "Tambah tablet → show a QR" (see the ship list). |
| Aturan peringatan (alert rules) | **simplify** | The default is "SOS, absent, critical incident → owner's WhatsApp". A rule board for a 1-person firm is too much. |
| Aturan penggajian (payroll rules) | **simplify** | Move it under Payroll. Add a wage rate. |
| Riwayat notifikasi (delivery log) | **flag** | Only for debugging. |
| Channels (SMTP, WhatsApp API) | **kill for the buyer** | The hosted service provides it. Self-host keeps it under platform-admin. |
| Ops alert rules, ops delivery log | **kill for the buyer** | Operator-only. Not his. |
| Backups, system status, system update | **kill for the buyer** | Hosted: our job. Self-host: platform-admin only (as today). |

### Mobile (tablet)

| Screen | Verdict | Reason |
|---|---|---|
| Server setup (address, organisation code, Keycloak URL) | **kill** | Replace with "Pindai QR pemasangan" (scan the setup QR). |
| Device login (username, password) | **kill** | Folded into the pairing QR. |
| Pending approval | **simplify** | The pairing QR is the approval. Keep the revoked state. |
| PIN lock with name list, SOS without PIN | **keep** | Right for a shared post phone. |
| Home (round progress, ledger, report tiles) | **keep** | |
| Clock in and out with selfie and GPS | **keep** | |
| Patrol, scanner, manual check-in with photo | **keep** | The core loop is good. |
| Incident (category, severity, 5 photos) | **keep** | |
| Defect | **flag** | Follows the web verdict. |
| Visitors | **flag** | Per-site switch. |
| SOS alerts list (supervisor acknowledges) | **keep** | |
| Outbox (send queue) | **simplify** | Show a "3 belum terkirim" (3 not sent) badge. A full screen only when items failed. |
| Device info | **keep** | Behind the supervisor gate. |
| *(missing)* Owner view on his phone | **ship** | See the ship list. |

---

## Kill list

Features that add complexity without earning their place for a 5–50 guard firm. The data underneath stays in every
case; the screen or step goes away.

1. **The "Panduan pengaturan" checklist** (`/setup`). It is a second onboarding with a different order. Keep only the
   wizard.
2. **"Semua lokasi" as its own page.** Fold it into "Hari ini".
3. **The "Sinyal kecurangan" page and its 9 flag types.** Replace it with an inline badge on records and one count in
   the monthly summary.
4. **6 of the 9 reports**: Rapor layanan (service scorecard; merge into the monthly client report), Kehadiran harian
   (daily attendance; the Attendance page already shows it), Kepatuhan patroli and Kepatuhan jadwal patroli (patrol
   completion and schedule compliance; both go into the monthly client report), KPI satpam (guard KPI; a column on the
   Guards page), Log ekspor (export log; operator-only).
5. **Per-checkpoint "SLA" minutes** in the default route form. Keep one "patroli tiap N jam" (patrol every N hours)
   per route.
6. **The "Kode QR" text box** on each checkpoint row. Codes are signed by the server; typing a custom one is legacy.
7. **"Keycloak user ID"** under Advanced on the guard form.
8. **"Alamat login (Keycloak)" and "Kode organisasi"** on the tablet. The pairing QR carries both.
9. **Tablet accounts with passwords.** Replace them with the pairing QR, which signs the tablet in as its device.
10. **Platform settings in the buyer's Settings** (Channels, Ops rules, Ops log, Backups, System status, System update)
    when hosted.
11. **The free-text time zone field.** A three-option dropdown, WIB / WITA / WIT.
12. **The Grafana SSH-tunnel story** in the operator guide for non-developers. Hosted: invisible. Self-host: an
    "Advanced" appendix.
13. **The Denah (floor plan) and Kerusakan (defects) tabs by default.** Hide them behind a site switch.

---

## Ship list

| # | Feature | Size | Why it matters |
|---|---|---|---|
| 1 | **GARDA hosted.** One tenant per vendor at `namaperusahaan.garda.id`. Sign up, create a password, done. Self-host stays the enterprise tier. | **large** | Without it, nobody without an IT team can buy. It removes the server, DNS, GHCR token, private CA, Keycloak exposure and SSH tunnels at once. |
| 2 | **Tablet pairing by QR.** "Tambah tablet" (add tablet) on the web shows a one-time QR containing server, organisation and a short-lived device enrolment token. The tablet scans it, is approved by that act, and picks its site from the QR. | **medium** | Turns 9 steps on two devices into one scan. It is the step most likely to make him quit. |
| 3 | **Correct payroll.** Add a monthly wage or an hourly rate per guard (default: the site's UMK, the regional minimum wage), compute gross = wage + overtime × multiplier + allowances, and export to Excel. If not now, **remove the "Gaji kotor" column** today. | **medium** (small for the removal) | A wrong salary number loses the whole sale. Payroll is one of his four reasons to buy. |
| 4 | **WhatsApp alerts that work on day one.** The hosted service sends through its own WhatsApp gateway. The owner types his number in the wizard, and SOS, absences and critical incidents arrive. | **medium** | He lives on WhatsApp. An SOS that only reaches a browser tab means no SOS. |
| 5 | **Owner phone view.** The web app installed as a PWA (`manifest.webmanifest` and `sw.js` already exist) with an "Owner" mobile layout: today's sites, open SOS, and a big "Tanggapi" button. | **small–medium** | He checks his business from his phone. Most of this is already built; it needs a mobile-first home and an install prompt. |
| 6 | **Monthly client report, sent automatically.** The proof pack restyled with page 1 in plain Indonesian (patrols on time %, incidents and how they were handled, attendance %, photos) and the hash and signature on the last page. It is emailed or sent by WhatsApp to the client contact on the 1st of the month. | **medium** | This is what he sells to his clients. It makes GARDA visible to the people who pay him. |
| 7 | **Indonesian sign-in.** An Indonesian GARDA-branded Keycloak login theme, TOTP optional for the owner and client users (or WhatsApp OTP instead), and passkeys later. | **small–medium** | The first screen sets trust. Today it is English and asks for an authenticator app. |
| 8 | **QR sheet as a PDF download**, sized for laminated A6 stickers, with the site name, checkpoint name and a "Scan dengan GARDA" (scan with GARDA) line. | **small** | He sends it to a print shop on WhatsApp. `window.print()` doesn't do that. |
| 9 | **Guard phone number and WhatsApp invite.** Add a phone field. "Kirim PIN lewat WhatsApp" (send PIN on WhatsApp) opens wa.me with a prefilled message. | **small** | This is how he talks to guards today. |
| 10 | **Play Store listing** (private or unlisted track) instead of a sideloaded APK. | **small** (process) | "Install from unknown sources" looks like malware to a non-technical buyer. |

---

## Breaking-change proposals

| Change | What breaks | What improves |
|---|---|---|
| **Roles go from 5 to 3:** `pemilik` (owner: admin + HR + realm settings), `supervisor`, `klien` (client). `platform-admin` leaves the buyer's UI when hosted. | Keycloak role mapping, `web/src/lib/roles.ts` capabilities, API authorization, tests, realm template. Existing HR-only users need a migration (HR becomes owner, or supervisor with payroll). | One person, one role. No "which role am I?" for a 20-guard firm. |
| **Tablet accounts are replaced by pairing tokens** (ship list item 2). | The `device` Keycloak user flow, `DeviceAccounts.tsx`, mobile `DeviceLoginScreen` and `ServerSetupScreen`, `docs/ops/tablets.md`. Tablets already enrolled keep working; new ones use QR. | Unboxing to a first scan in under 5 minutes. |
| **Payroll's gross column is removed until wages exist.** | The `GrossRupiah` field in the recap, the `totals_hash` input (D-134 seal: the hash input changes, so only new recaps use the new shape), and the Gadjian and Talenta templates that map gross. | No false number on screen. |
| **Reports go from 9 to 3** (monthly client report, attendance and hours, incidents). | Report routes and caps, the export log page, the scorecard page, deep links in docs and the sales guide. | One obvious answer to "what do I send my client?". |
| **"Hari ini" and "Semua lokasi" become one home.** | The `/overview` route (redirect it to `/`) and the `viewOverview` cap. | One home page. |
| **"Panduan pengaturan" is replaced by the wizard.** | The `/setup` route (redirect to `/setup/wizard`), the sidebar "Lanjutkan setup" (continue setup) card target, and `lib/onboarding.ts` step lists, merged into one ordered list. | One onboarding, one order. |
| **Glossary sweep (Indonesian).** "SLA" → "batas waktu" (time limit), "checkpoint" → "titik", "NIK" → "No. karyawan", "Kode organisasi" → gone, time zone free text → "WIB/WITA/WIT", "Paket bukti" (proof pack) → "Laporan bulanan klien" (monthly client report). | The i18n keys stay; only values change, plus `glossary.test.ts` and the sales-guide screenshots. | Plain Indonesian he would use himself. |
| **Payroll rules move from Settings → Notifikasi to Laporan Penggajian → Aturan** (payroll report → rules). | The settings tab key `payroll` and deep links. | Rules live next to what they change. |
| **Site form: the 6 minute-settings and the scan radius go behind "Lanjutan" (advanced).** | Nothing in the API; it is layout only. | A new site needs a name and a time zone, nothing else. |

---

## 30-day ship roadmap

### Slice 1: days 1–14, "remove the walls"

1. **Payroll: remove "Gaji kotor"** (small, day 1–2). Stops the false number now.
2. **Glossary sweep and the 3-option time zone dropdown** (small).
3. **Indonesian Keycloak login theme**, and TOTP optional for owner and client (small–medium).
4. **Tablet pairing by QR** (medium). Needs an Architect design first: the enrolment token's lifetime, what it may do,
   replay protection, and the device state machine (`unpaired → pairing → paired → revoked`).
5. **One onboarding.** Kill `/setup` and put the pairing QR into wizard step 5 (small, after item 4).
6. **QR sheet as PDF** (small).
7. **Hosted: decide TAQ-38** (owner decision, day 1) and start the tenant provisioning design (large; continues
   into slice 2).

### Slice 2: days 15–30, "make it sell itself"

1. **WhatsApp alerts on day one through the hosted gateway** (medium, depends on hosted).
2. **Owner phone view (PWA install and a mobile home)** (small–medium).
3. **Monthly client report, auto-sent** (medium).
4. **Cut reports 9 → 3, fold "Semua lokasi" into "Hari ini", and turn the fraud-signal page into badges** (medium in
   total).
5. **Roles 5 → 3** (medium; do it after hosted so `platform-admin` leaves cleanly).
6. **Guard phone number and the WhatsApp PIN invite** (small).
7. **Wage rate and correct gross** (medium). If it doesn't fit, it goes first in day 31+.

**Day 31+:** Play Store listing, hiding defects, visitors and floor plan behind site switches, and the hosted pilot with
3 real firms.

---

## Open questions for the owner

1. **Hosted or self-host-first?** Every top finding gets smaller with hosting. Hosting brings the legal questions
   TAQ-38 already lists (licence wording, the AGPL parts). This is the owner's decision, and the roadmap depends on it.
2. **Payroll scope:** should GARDA compute pay (wage rates, BPJS later), or stop at hours and export? If it stops at
   hours, rename the screen to "Rekap jam kerja" (work-hours recap) and never show rupiah except allowances.
3. **Personal phones vs shared post tablet:** the app is a shared post device with PINs. Many small firms give each guard
   nothing and expect them to use their own phone. Do we support a personal-phone mode (one guard per device, no name
   picker)? That would be a separate design.
