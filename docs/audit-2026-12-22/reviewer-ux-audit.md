# UX audit: GARDA as seen by a non-technical Indonesian owner

Date: 2026-12-22. Base: `init` @ `c2d2e40`. Reviewer: `reviewer-ux-audit` worker.

Personas:

- **Pak Agus**: owns a security company. Uses WhatsApp, Excel and an Android phone. Does not write code, run Docker or read English stack traces. Speaks Bahasa Indonesia.
- **The guard**: lower literacy, cheap Android phone or shared tablet, small screen, often outdoors.

## How this audit was run

| Surface | Method | Label used below |
|---|---|---|
| Web dashboard | Demo build (`vite build --mode demo`) served under the production CSP by `.claude/skills/verify/verify.mjs launch --port 4291`, driven with Playwright and the installed Chrome. Every route was walked at 1280 px and at **360 px**, once with the sample data and once after "Mulai dari kosong" (empty organisation). I triggered errors by doing the actions (weak PIN, mismatched PIN, empty required field, overlapping shift, attendance correction with no reason, deactivating a site that is in use, downloading a stored proof pack that does not exist). | **seen live** |
| Web, things demo mode cannot show | Keycloak login page, an unreachable backend, 5xx answers, real WhatsApp/SMTP delivery. Read from `web/src/i18n/*`, `web/src/i18n/errors.ts`, `infra/keycloak/*`, `docs/runbook.md`. | **read from code** |
| Mobile (Flutter guard app) | No Android emulator on this PC, and the app needs a real backend and Keycloak to get past its login. Instead I ran the app's own screenshot harness (`flutter test mobile/screenshots/ --update-goldens`). It renders the real screen widgets with fake data at tablet size (1280×800) and phone size (**400×860**, not 360). That shows layout and copy. It does not show camera, GPS, real offline behaviour, sunlight readability or performance on a cheap phone. | **seen live (harness render)** for rendered screens, **read from code** for the rest |

Screenshots used by this doc are in [`reviewer-ux/`](reviewer-ux/).

Overall: the Indonesian copy is far better than usual for a product like this. Most strings are plain, specific and say what to do next. The glossary ([docs/glossary.md](../glossary.md), D-080) and the error-code translation table ([web/src/i18n/errors.ts](../../web/src/i18n/errors.ts)) are doing their job. The pages are mostly fine. Pak Agus is most likely to give up **before he reaches them**: on install, the English Keycloak login, the mandatory authenticator app, WhatsApp Cloud API setup, and a setup flow split into two lists that disagree. The details below are ranked with that in mind.

---

## Executive summary

Ranked by "would Pak Agus abandon the product on this?"

1. **The first login is an English Keycloak page and needs an authenticator app, before he sees a single Indonesian word** (read from code). The realm template sets no login theme and no Indonesian locale (`infra/keycloak/realm-template.json`, no `loginTheme`/`internationalizationEnabled`/`defaultLocale`). Admins must enrol TOTP on first login (`web/src/i18n/users.id.ts:86`, `docs/runbook.md:198-205`). For a WhatsApp-and-Excel user, a "Mobile Authenticator Setup" QR page in English is where he stops.
2. **Getting alerts on WhatsApp means setting up Meta's WhatsApp Cloud API**: an approved template with exactly one `{{1}}` parameter, a "Phone number ID" from WhatsApp Manager, and an API URL (`web/src/i18n/admin.id.ts:259-264,435-438`, `web/src/i18n/id.ts:407-412`). Pak Agus cannot do this alone. Without it, SOS alerts only reach people who have the dashboard open or browser push turned on.
3. **Two setup flows with near-identical names that disagree** (seen live). "Panduan pengaturan" (`/setup`, 6 steps) and "Pengaturan terpandu" (`/setup/wizard`, 7 different steps) show at the same moment: checklist "5 dari 6 langkah selesai" next to wizard "Pengaturan selesai". The wizard starts with "Perusahaan klien", which a one-company owner does not have ([screenshot](reviewer-ux/web-wizard-client-first.png)).
4. **Connecting a tablet takes three hand-offs and a code that looks like a database name** (seen live + read from code). Create a tablet account on the web, type the server address and "Kode organisasi" `securepatrol-client1` on the tablet (`mobile/lib/l10n/strings.dart:67-70`), then approve it back on the web. The tablet's setup screen has an "Alamat login (Keycloak)" field under "Pengaturan lanjutan".
5. **Install and update instructions are English runbook pages** (read from code). The web UI sends him there: "ikuti langkah rilis di runbook operasional pada server" (`web/src/i18n/system.id.ts:12`), "Langkah pemulihan ada di runbook operasional" (`web/src/i18n/admin.id.ts:302`), "Minta operator mengatur VENDOR_REALM" (`admin.id.ts:324`), and "docs/runbook.md, bagian 2" written into a wizard step (`web/src/i18n/onboard.id.ts:28-29`).
6. **On a 360 px phone the dashboard's SOS banner draws the timer over the guard's name** (seen live, [screenshot](reviewer-ux/web-360-dashboard-sos.png)): "Yusuf Maulana menekan SOS" is covered by "12:00". The site name is cut to "Kantor Pusat…". This is the most important line in the product, and he will check it on his Android phone.
7. **The most-used words for patrol performance are English/technical**: "SLA", "Pelanggaran SLA", "checkpoint", "KPI", "Roster", "Online/Offline", "Push aktif", "Reset ke pending" (jargon log below). Reports a client will read say "pelanggaran SLA" (`web/src/i18n/ops.id.ts:42`, `id.ts:271`).
8. **Settings mixes owner tasks with operator tasks**. An owner who self-hosts holds both roles and sees **11 sections**, including "Alert operasional", "Log alert operasional", "Status sistem" ("Menarik image", "Memverifikasi tanda tangan"). Only 3–4 of them are things he needs (proposal below).
9. **"Reset ke pending" sits next to "Cabut" on every active tablet** (seen live, [screenshot](reviewer-ux/web-devices-reset-pending.png), `web/src/pages/settings/DevicesTab.tsx:306,336`). Its dialog says "push token" and "di-pair ulang" (`admin.id.ts:204-205`). One wrong tap takes a post's tablet offline.
10. **The guard app mixes two looks and repeats itself** (seen live, harness). The home screen is dark ("Night Desk"), while clock-in, the send queue and reports are light. "Pindai titik patroli" appears four times on one home screen ([screenshot](reviewer-ux/mobile-home-tablet.png), `mobile/lib/features/home/home_screen.dart:251,316,450`). A dark UI is hard to read in direct sun.

---

## Jargon log

"Where" gives the screen, then the string's file:line (Indonesian dictionary). Breaking renames are fine (the task allows them).

### Web dashboard

| Term (as shown) | Proposed Bahasa Indonesia | Where |
|---|---|---|
| SLA (menit) | Batas waktu (menit) | Patroli → Rute → Ubah: `web/src/i18n/id.ts:287` |
| Kosong = tanpa SLA | Kosongkan jika tidak ada batas waktu | Route editor: `id.ts:288` |
| Pelanggaran SLA | Titik terlambat | Patroli → Riwayat, laporan patroli: `id.ts:271`, `ops.id.ts:42` ("{b} pelanggaran SLA"), `ops.id.ts:47` ("{n} SLA") |
| SLA titik terlewat / Checkpoint SLA terlewat | Titik patroli terlambat dipindai | Pengaturan → Aturan peringatan: `id.ts:395`, `admin.id.ts:217` |
| "SLA = batas menit untuk mencapai…" | "Batas waktu = berapa menit paling lama dari titik sebelumnya ke titik ini" | Route editor help: `ops.id.ts:75-76` |
| checkpoint (mixed with "titik") | titik (patroli) everywhere | Dashboard "Checkpoint "{cp}" terlambat" `ux.id.ts:77`; "Progres checkpoint langsung" `ux.id.ts:89`; reports `admin.id.ts:17,236-239`; GPS help `ops.id.ts:81` |
| scan (in ID text) | pindai | `ops.id.ts:81` ("dipelajari dari scan satpam"), `push.id.ts:78` ("Scan titik terlewat") |
| ronde / putaran / sesi (one concept, three words) | putaran patroli | `admin.id.ts:63` "Ronde patroli", `ops.id.ts:69` "per putaran", `id.ts:260` tab "Sesi" |
| Sesi (tab) | Riwayat patroli | Patroli tab: `id.ts:260` (the page already says "Riwayat" in `ops.id.ts:24`; one of them is stale) |
| Langsung (tab) | Sedang berjalan | Patroli tab: `id.ts:259` |
| Roster mingguan | Jadwal mingguan | Jadwal tab: `people.id.ts:113`; "mengisi roster" `people.id.ts:111` |
| Templat berulang / pola shift | Pola shift (pick one) | `id.ts:211` vs `people.id.ts:114` |
| Antrean tinjauan | Perlu dicek | Kehadiran tab: `id.ts:187` (the newer key `people.id.ts:65` already says "Perlu ditinjau") |
| KPI satpam | Nilai kinerja satpam | Laporan: `id.ts:338`, `admin.id.ts:22` |
| Patroli % / Kehadiran % / Jadwal % | Patroli (%) etc. as column headers are OK; tooltip in words | Reports: `id.ts:343-345`, `patrol2.id.ts:167` |
| Median waktu sampai SOS ditanggapi | Waktu tanggap SOS (nilai tengah) | Rapor layanan: `scorecard.id.ts:28` |
| Unduh CSV / Ekspor CSV | Unduh untuk Excel | Reports: `admin.id.ts:26`, `id.ts:64-65` (the export menu already offers "Excel (.xlsx)", `patrol2.id.ts:9`) |
| Log audit | Riwayat perubahan | Sidebar + page title: `platform.id.ts:6,97` |
| Sinyal kecurangan | Data janggal (sounds less like an accusation against his own guards) | Sidebar + page: `flags.id.ts:5-6` |
| Tanda / Bertanda | Catatan janggal | Flags filters: `platform.id.ts:36-38` |
| Amandemen / Diamandemen | Koreksi / Dikoreksi | Insiden detail: `id.ts:310-315`, `ops.id.ts:106-112` (the badge already says "Diubah", `patrol2.id.ts:181`) |
| Hash / Hash rantai / Nomor entri / rantai | Kode bukti; hide the hash behind "Detail teknis" | Evidence block on every record: `ux.id.ts:125-164` |
| garda-verify, sidik kunci, mem-pin kunci, UNSIGNED TAIL, "Ekor belum ditandatangani" | Move to a "Detail teknis" fold; say "Paket bukti belum ditandatangani penuh" | Paket bukti / Log ekspor: `proofpack.id.ts:16-18`, `exports.id.ts:41`, `ux.id.ts:148-157` |
| Online / Offline | Tersambung / Tidak tersambung | Tablet list: `admin.id.ts:180-183` |
| Push aktif / Tanpa push | Notifikasi aktif / Notifikasi mati | Tablet list: `push.id.ts:108-111` |
| Reset ke pending / di-pair ulang / push token | "Minta persetujuan ulang"; body: "Tablet harus disetujui lagi sebelum bisa dipakai." | Tablet row + dialog: `admin.id.ts:204-207` |
| Jendela absen (menit) | Batas waktu absen (menit sebelum/sesudah shift) | Lokasi form: `id.ts:363` |
| Asia/Jakarta (raw tz id) | WIB / WITA / WIT | Lokasi card, Kehadiran "waktu Asia/Jakarta", Log audit "Waktu dalam Asia/Jakarta", Flags footer (seen live). The form hint already maps them, `admin.id.ts:157` |
| ID pengguna Keycloak | remove from the guard form, or "Akun dasbor (jika satpam juga login di web)" | Satpam → Ubah → Lanjutan: `id.ts:256`, `web/src/pages/guards/GuardModal.tsx:151` |
| realm Keycloak / Organisasi khusus (realm Keycloak) / VENDOR_REALM | "Login terpisah untuk klien ini"; drop the operator variable from the UI | Perusahaan klien: `admin.id.ts:311,317-318,324` |
| Kanal / Kanal pengiriman / Saluran pengiriman / Pengaturan saluran | Cara kirim peringatan (one term) | `id.ts:355`, `admin.id.ts:122`, `patrol2.id.ts:202`, `platform.id.ts:147` |
| SMTP, Host, Port, STARTTLS, SSL, Token akses, URL API, ID nomor telepon, Nama/Bahasa templat | Keep behind "Lanjutan"; front-load "Email kantor" and "Nomor WhatsApp" | Kanal pengiriman: `id.ts:401-413`, `admin.id.ts:257-266,429-438` |
| "******** mempertahankan rahasia yang tersimpan" | "Biarkan bintang-bintang ini jika sandi tidak berubah" | `id.ts:413` |
| Alert operasional / Log alert operasional | Peringatan sistem / Riwayat peringatan sistem | Settings (operator): `platform.id.ts:62-70` |
| Operator platform / peran "platform-admin" | Pengelola server | `platform.id.ts:7,84` |
| worker | "layanan latar" or drop it | Backups: `id.ts:427`, `admin.id.ts:295-296` |
| bucket penyimpanan berversi, runbook operasional | "disimpan di server cadangan"; remove "runbook" | Backups: `admin.id.ts:302` |
| Menarik image / build / installer / OTP / PLATFORM_ADMIN_REALMS | "Mengunduh versi baru" / "versi tanpa nomor" / "kode dari aplikasi autentikator"; remove the env var | Status sistem: `system.id.ts:9,44,53,58` |
| Parameter, ID permintaan, Peramban / aplikasi | Hide in a "Detail teknis" fold | Log audit detail: `platform.id.ts:107-110` |
| X (%) / Y (%) | Hide (the marker is draggable) | Denah placement: `patrol2.id.ts:61-62` |
| Kesalahan autentikasi | Gagal masuk | Login error screen: `id.ts:21` |
| Reset login / "/?reset" | Ulangi masuk | Login stuck screen: `id.ts:24-27` |
| Autentikator / OTP | "Aplikasi kode (Google Authenticator)" | Users: `users.id.ts:50-53,86` |
| HR / Penggajian, Supervisor | OK (common Indonesian office words) | — |

### Guard app (mobile)

| Term (as shown) | Proposed Bahasa Indonesia | Where |
|---|---|---|
| Kode organisasi, contoh `securepatrol-client1` | "Kode perusahaan", example `PTLOGISTIK` (a short code, or a QR to scan) | Server setup: `mobile/lib/l10n/strings.dart:67-68` |
| Alamat login (Keycloak) | remove; auto-detect | Server setup → Pengaturan lanjutan: `strings.dart:70-71` |
| Masuk sebagai perangkat | Masuk dengan akun tablet | Login: `strings.dart:73` |
| Detail teknis: akun perlu peran "device" | drop it; "Ini bukan akun tablet. Minta akun tablet ke admin." | Login error: `strings.dart:82` |
| Online / Offline | Tersambung / Tidak ada internet | Header, every screen: `strings.dart:52-53` |
| Live (badge) | Berjalan | Night Desk home: `mobile/lib/l10n/strings_patrol.dart:40` |
| Check-in manual / Simpan check-in / check-in tanpa QR | Catat tanpa QR / Simpan / catat tanpa QR | Patrol: `strings.dart:160`, `strings_patrol.dart:33,37` |
| Lokasi GPS / Lokasi didapat (±8 m) | Posisi GPS / Posisi ditemukan (glossary rule: "Lokasi" is the site) | Absen masuk: `strings.dart:139-142` |
| Buka offline / Terverifikasi | PIN belum dicek server / PIN sudah dicek | Home header badge: `mobile/lib/l10n/strings_security.dart:11-12` |
| Antrean kirim / Antrean | Data belum terkirim | Home tile, outbox title: `strings.dart:132,240`, `strings_patrol.dart:43` |
| Notifikasi push, Token belum terkirim, Kirim ulang token, Tidak dikonfigurasi | Notifikasi; "Belum tersambung"; "Coba sambungkan lagi"; "Belum diatur" | Device info: `mobile/lib/l10n/strings_push.dart:2-13` |
| HTTPS (CA privat terpasang), Selisih jam server | Move to a supervisor-only fold | Device info: `strings_security.dart:36-39` |
| "{h} j {m} menit" | "{h} jam {m} menit" | Patrol elapsed: `strings_patrol.dart:7` |
| ID data sudah dipakai data lain di server | "Data ini bentrok dengan data di server. Tunjukkan layar ini ke supervisor." | Outbox: `strings_security.dart:73` |

---

## Error-message log

The web is good here. `errorText()` never shows raw server English in Indonesian and adds a support code to 5xx answers (`web/src/i18n/errors.ts:398-444`). Every error I triggered live came back as a plain Indonesian sentence. The table lists the ones that still leak technical words, plus one mobile gap.

| Error | What it says now | What it should say | Seen / file:line |
|---|---|---|---|
| Weak PIN (1234) | "PIN terlalu mudah ditebak." | OK; add: "Hindari 1234, 0000 atau tanggal lahir." | seen live, `errors.ts` `weak_pin` |
| PIN mismatch | "PIN tidak sama." | "Kedua PIN tidak sama. Ketik ulang." | seen live, `id.ts:250` |
| Overlapping shift | "Satpam sudah memiliki shift pada waktu itu." | OK; add the clashing time: "…pada waktu itu (07.00–15.00). Pilih jam lain." | seen live, `errors.ts` `shift_overlap` |
| Correction without reason | "Tuliskan alasannya — alasan disimpan di log audit." | "Tuliskan alasannya. Alasan ini tercatat di riwayat perubahan." | seen live, `people.id.ts:96` |
| Deactivate a site with upcoming shifts | "Lokasi ini masih punya shift mendatang. Hapus atau pindahkan dulu, lalu nonaktifkan." | **Dead end**: no bulk delete, so he would have to delete dozens of shifts one by one. Say: "Lokasi ini masih punya {n} shift mendatang. [Hapus semua shift mendatang lalu nonaktifkan]" | seen live, `errors.ts:231-234` |
| Stored proof pack missing | "Tidak ada paket bukti yang disimpan untuk bulan itu. Buat yang baru." | OK; turn "Buat yang baru" into a button | seen live, `errors.ts` `proof_pack_not_kept` |
| Login server down (Keycloak) on Users page | "…Detail teknis: server login (Keycloak) tidak dapat dihubungi atau belum disiapkan…" | "Daftar pengguna tidak bisa dibuka sekarang. Coba lagi beberapa menit lagi; jika tetap gagal, hubungi pengelola server." (the test `errors.test.ts:120` pins the word "Keycloak" and has to change too) | read from code, `errors.ts:20-23` |
| Login failure screen | "Kesalahan autentikasi" / "Tidak dapat terhubung ke server login." | "Gagal masuk" / "Halaman login tidak bisa dibuka. Periksa internet Anda, lalu coba lagi." | read from code, `id.ts:21-22` |
| Email server not found | "Nama server email tidak ditemukan. Detail teknis: DNS tidak menemukan nama SMTP itu." | "Alamat server email salah atau tidak ditemukan. Periksa ejaannya." | read from code, `errors.ts:225` |
| WhatsApp phone ID not digits | "Phone number ID hanya boleh berisi angka." (English term left in) | "ID nomor WhatsApp hanya boleh berisi angka." | read from code, `errors.ts:230` |
| TLS failed | "Koneksi aman (TLS) gagal — periksa host dan port." | "Tidak bisa tersambung aman ke server email. Periksa alamat dan nomor port." | read from code, `errors.ts:318` |
| Delivery failed, generic | "Pengiriman gagal (detail di log server)." | "Pesan gagal terkirim. Coba lagi; jika tetap gagal, hubungi pengelola server." | read from code, `errors.ts:321` |
| Realm unknown | "Organisasi (realm) ini belum disiapkan di server." | "Login klien ini belum disiapkan. Hubungi pengelola server." | read from code, `errors.ts:256` |
| Clients feature off | "…Minta operator mengatur VENDOR_REALM." | "Fitur perusahaan klien belum aktif. Hubungi pengelola server." | read from code, `admin.id.ts:324` |
| Web update not allowed | "…Atur PLATFORM_ADMIN_REALMS dan masuk dengan OTP." | "Pembaruan dari web belum diaktifkan di server ini." | read from code, `system.id.ts:53` |
| Platform-only action | "Hanya operator platform (peran platform-admin)…" | "Hanya pengelola server yang dapat melakukan ini." | read from code, `errors.ts:84-87` |
| Generic 409 | "Bertentangan dengan data saat ini. Muat ulang lalu coba lagi." | "Data ini baru saja diubah orang lain. Muat ulang halaman, lalu coba lagi." | read from code, `errors.ts:357` |
| Backend unreachable | "Tidak dapat menghubungi server. Periksa koneksi Anda." | OK | read from code, `errors.ts:363` |
| 5xx | "Terjadi kesalahan di server. Coba lagi. Kode untuk tim dukungan: {id}" | OK, and good | read from code, `errors.ts:88,364` |
| **Mobile, untranslated server code** | Falls back to the **server's raw English message** | Fall back to "Terjadi kesalahan. Tunjukkan layar ini ke supervisor." and show the code small. | read from code, `mobile/lib/l10n/strings.dart:22-26` (`S.error` returns `fallback`) |
| Mobile, tablet account wrong role | "…Detail teknis: akun perlu peran \"device\"." | "Akun ini bukan akun tablet. Minta akun tablet ke admin." | read from code, `strings.dart:82` |
| Mobile, camera denied | "Kamera tidak bisa dibuka. Izinkan akses kamera di pengaturan, atau gunakan check-in tanpa QR." | Add a button "Buka pengaturan kamera"; rename "check-in" to "catat tanpa QR" | seen live (harness), `strings_patrol.dart:33` |

One more, seen live but not an error message. The SOS live region (the screen-reader announcement) reads **"SOS — —. Rina Wulandari menekan SOS…"** on pages where the site list has not loaded, because `siteOf(a)?.name ?? '—'` falls back to a dash (`web/src/components/SosBanner.tsx:149`).

---

## Empty-state log

Seen live with "Mulai dari kosong" (no sites). Every site-scoped page then shows the same "Selamat datang di GARDA" welcome card. That is good: no blank screens and one clear button. The empty states inside pages (seen in the code and in the sample-data run with filters) are mostly helpful and point to the next action.

| Screen | Current empty state | Proposed (Bahasa Indonesia) |
|---|---|---|
| Hari ini / any site page, no site | Welcome card with 6 steps and "Mulai pengaturan terpandu" (seen live) | Keep. Make the 6 steps match the wizard (see onboarding). |
| Panduan pengaturan, no site | "Ikuti langkah berikut agar **—** siap beroperasi penuh." A literal dash stands in for the site name (seen live, `web/src/pages/Setup.tsx:82`, `ux.id.ts:23`) | "Ikuti langkah berikut agar lokasi pertama Anda siap beroperasi penuh." |
| Pengaturan terpandu, no site | Step 1 "Perusahaan klien" opens first with an empty name field (seen live) | Start at "Lokasi". Ask about clients only after: "Apakah lokasi ini milik klien Anda? (boleh dilewati)". |
| Sinyal kecurangan, nothing flagged | A full filter form with 9 flag names, then "Tidak ada tanda" (seen live) | "Belum ada data janggal. GARDA otomatis menandai absen atau pindaian yang mencurigakan, misalnya jam tablet salah atau pindai dari jauh." Hide the filters until there is data. |
| Log audit, nothing | A filter form with 16 section names, then "Tidak ada catatan" (seen live) | "Belum ada perubahan tercatat. Setiap kali Anda atau staf mengubah data, catatannya muncul di sini." |
| Patroli → Langsung, nothing running | "Belum ada patroli yang berjalan" + how a patrol starts (`ops.id.ts:38-40`) | Keep. |
| Patroli → Rute, none | "Belum ada rute patroli" + "Buat rute pertama" (`ops.id.ts:61-65`) | Keep; say "titik" not "titik periksa". |
| Kehadiran, no shifts | "Tidak ada shift pada hari ini" + "Buka jadwal" (`people.id.ts:84-86`) | Keep. |
| Jadwal → Pola shift, none | Example "Budi, 07:00–15:00, Senin sampai Sabtu" (`people.id.ts:141-142`) | Keep; a good example. |
| Satpam, none | "Belum ada satpam" + what a PIN is for (`people.id.ts:47-48`) | Keep. |
| Pengaturan → Tablet, none | "Belum ada tablet terdaftar" + 3 steps (`admin.id.ts:194-203`) | Keep, but step 1 should say where to get the app (Play Store link or a QR to the APK). |
| Pengaturan → Aturan peringatan, none | "Belum ada yang diberi tahu" + "Atur peringatan SOS" (`admin.id.ts:248-250`) | Keep; good. |
| Insiden / SOS / Kerusakan / Tamu | Each explains where the data comes from (`ops.id.ts:96-97,123-125,134-135,142-143`) | Keep. |
| Laporan (each) | Title + why it is empty + next action (`admin.id.ts:89-108`) | Keep. |
| Pengguna & akses | Never empty (the admin is always listed) | n/a |
| **Mobile** home, "Hari ini" card with nothing yet | The card body just repeats "Pindai titik patroli" (seen live, harness, `home_screen.dart:442-450`) | "Belum ada kegiatan hari ini. Absen masuk lalu mulai patroli." |
| **Mobile** lock screen, no guards | "Belum ada satpam untuk lokasi ini. Minta administrator menambahkan satpam dan PIN di web." (`strings.dart:101`) | "Belum ada nama satpam di tablet ini. Hubungi admin kantor." (the guard cannot act on "di web") |
| **Mobile** buku tamu, none | "Tekan "Tamu masuk" setiap ada tamu atau kendaraan datang." (`mobile/lib/l10n/strings_reports.dart:51`) | Keep; good. |

### Loading states

- Web: skeletons on tables (`web/src/components/LoadingSkeleton.tsx`) and "Memuat…" text elsewhere. They are on-brand. **One wrong-while-loading state, seen live**: right after navigation, "Panduan pengaturan" showed "**1 dari 6 langkah selesai**" with steps 2–6 unchecked, then changed to "5 dari 6" once data arrived ([screenshot](reviewer-ux/web-setup-loading-1of6.png)). The progress counts steps whose query has not loaded yet as "not done" (`web/src/hooks/useSetupProgress.ts`). Show a skeleton until every count is known.
- Web: "Akun tablet (0) … Memuat…" showed for a moment on Pengaturan → Tablet while two tablets were listed as active above it (seen live). Showing (0) before loading finishes reads as "you have no accounts".
- Mobile: "Memeriksa PIN…", "Memeriksa setiap 10 detik…" (`strings.dart:86,100`): fine.

### 360 px

No page scrolls sideways at 360 px: `document.scrollWidth == 360` on every route (seen live). Wide tables scroll inside their own box. Problems:

- **Dashboard SOS banner (Graphite variant)**: the timer overlaps "{guard} menekan SOS" and site names are cut to "Kantor Pusat…" ([screenshot](reviewer-ux/web-360-dashboard-sos.png), `web/src/components/SosBanner.tsx:243-261`). The red banner on the other pages wraps correctly.
- **Dashboard "Perlu tindakan"** rows cut to "2 kehadiran perlu ditin…", "Insiden Tinggi: Penyu…". The text that says what to act on is the part that gets cut.
- **Jadwal → Roster** is a 900 px-wide table (`min-w-[900px]`) inside a scroll box. At 360 px he sees one day at a time. Offer a per-guard or per-day list on phones.
- **Pengaturan** turns its side menu into a row of chips that scrolls sideways. "Tablet" and everything after it is off-screen, with no hint that more exists.
- Rapor layanan and Paket bukti: the month picker sticks out of its card by a few pixels.

---

## Mobile-app walk (guard persona)

Rendered by the app's screenshot harness at 1280×800 (tablet) and 400×860 (phone), Indonesian. Not run on a device. Camera, GPS, real offline behaviour, sunlight and a slow phone were **not** tested.

| Screen | Notes for the guard | Label |
|---|---|---|
| **Hubungkan tablet ke server** (`mobile/lib/features/setup/setup_screen.dart`) | A guard should never see this; it is an admin task. It asks for "Alamat server" and "Kode organisasi" (example `securepatrol-client1`), plus a Keycloak URL under "Pengaturan lanjutan" ([screenshot](reviewer-ux/mobile-server-setup.png)). Fix: the web's "Akun tablet baru" result should show **one QR** that carries server, organisation, username and password. The tablet scans it, done. | seen live (harness) |
| **Masuk sebagai perangkat** (login) | Username/password of a tablet account plus a tablet name. "Masuk & daftarkan tablet" is clear. | seen live (harness) |
| **Menunggu persetujuan** | Says exactly where the admin must click ("Pengaturan → Tablet"). Good. It polls every 10 s, so no dead end. | seen live (harness) |
| **Siapa yang bertugas?** (lock) | Big name cards with initials: good for low literacy. The employee number "GS-0101" in monospace competes with the name. On a 400 px phone it is 2 columns; with 20+ guards it becomes a long scroll, though there is a search ("Cari nama"). | seen live (harness) |
| **PIN pad** | Large keys, "Halo, Dedi", SOS reachable without PIN ("Tanpa PIN"). Good. Six boxes for a 4–6 digit PIN may confuse a guard with a 4-digit PIN ("must I fill all six?"). Show as many boxes as the guard's PIN has digits, or none. | seen live (harness) |
| **Beranda** (home, dark Night Desk) | Three labels for one action: "PILIH RUTE PATROLI / PATROLI / Pindai titik patroli", then "Mulai patroli". "Pindai titik patroli" appears 4× ([screenshot](reviewer-ux/mobile-home-tablet.png)). The tablet layout puts SOS in a narrow right column with a small button. Small grey caps text ("ANTREAN", "TITIK PATROLI") is hard to read outdoors. | seen live (harness) |
| **Beranda, phone, problem state** | A red card "Items that need attention" pushes the patrol button down; on the phone render the SOS bar is pinned at the bottom: good. (This harness shot is intentionally English.) | seen live (harness) |
| **Absen masuk** (light theme) | Clear: name, shift, time, optional selfie, GPS status, one big button. "Lokasi GPS" breaks the glossary (should be "Posisi GPS"). The theme jumps from dark home to a light page. | seen live (harness) |
| **Patroli berjalan** | Strong screen: "2 / 5", the next checkpoint name in large type, "Terlambat 5 menit" in red, a big "Pindai QR", and a fallback "Tanpa QR (foto)". The step strip "01 02 03…" with times in monospace is dense, but secondary. | seen live (harness) |
| **Pemindai** | "Pegang tablet sekitar 20 cm dari kode QR" is a good, concrete hint. When the camera is denied: text only, no button to open settings. | seen live (harness) |
| **Selesaikan patroli** | Confirms with the count of missed checkpoints ("akan dicatat terlewat"). Good. | seen live (harness) |
| **Lapor insiden** | Big icon tiles, "Apa yang terjadi?" / "Seberapa serius?" with plain severity words ("Perlu bantuan segera", "Bahaya, saat ini juga"). Best screen in the app for this persona. | seen live (harness) |
| **Lapor kerusakan / Buku tamu** | Quick-pick chips (CCTV, Lampu, Pintu…), KTP/SIM/Paspor, and examples in every field. Good. | seen live (harness) |
| **Antrean kirim** (outbox) | Plain explanation ("Semua laporan tersimpan dulu di tablet…"). Failed items show a red reason. "tanpa verifikasi PIN server" is jargon. "Belum pernah mengirim data" next to an item that has a send time reads as a contradiction. | seen live (harness) |
| **Tentang tablet** (device info) | Shows server, organisation, HTTPS CA, clock offset, push token state. A guard should not need any of it; put it behind the supervisor gate. | seen live (harness) |
| **SOS** | Hold 2 s, confirm, then a loud all-caps status when it fails ("SOS DITOLAK SERVER — hubungi supervisor lewat telepon sekarang"). Correct and actionable. "Detail ada di menu Antrean kirim" points a panicking guard at a menu; drop that clause. | read from code, `strings.dart:221-231` |

Cross-cutting for the guard:

- **Two visual languages** in one app: dark Night Desk (lock, home, patrol) and light (clock-in, reports, outbox). For a low-literacy user, a theme change reads as "a different app". Pick one, and test it outdoors in sunlight.
- **Untranslated server errors fall back to English** (`strings.dart:22-26`).
- English words still on screen: "Online/Offline", "Live", "check-in", "token", "HTTPS", "CA".

---

## Admin-console exposure (Keycloak)

**Is Keycloak shown to Pak Agus?** Yes, in five places. User management itself is wrapped well: "Pengguna & akses" creates users, roles, site limits, temporary passwords and OTP resets without the console (`web/src/pages/Users.tsx`, `docs/runbook.md:235-262`).

| Exposure | Where | Verdict |
|---|---|---|
| **The login page itself is stock Keycloak, in English** (no login theme, no `internationalizationEnabled`, no `defaultLocale`) | `infra/keycloak/realm-template.json` (only `passwordPolicy` set, line 23), `infra/keycloak/realms/*.json` | **Wrap.** Ship a GARDA login theme with `id` as the default locale, including the TOTP enrolment and "update password" pages. This is fix #1. |
| **Mandatory TOTP for admin/supervisor/HR/client users** | `users.id.ts:86`, `docs/runbook.md:198-209` | Keep the security, but explain it in Indonesian before redirecting ("Anda akan diminta memasang Google Authenticator…") and allow WhatsApp/email OTP or passkeys as alternatives. |
| **"Kirim email undangan" needs SMTP configured in the Keycloak console** (Realm settings → Email), separate from GARDA's own SMTP setting | `docs/runbook.md:255-260`; UI falls back with "Email undangan tidak dapat dikirim (email belum diatur atau ditolak)" `users.id.ts:90` | **Hide the console step**: have `keycloak-config.sh` copy GARDA's SMTP settings into the realm, or hide the invite option until it works. |
| **Guard form "ID pengguna Keycloak"** under Lanjutan | `id.ts:256`, `GuardModal.tsx:151` | **Hide.** Link a dashboard account from the Users page instead. |
| **Perusahaan klien: "realm Keycloak", "VENDOR_REALM"**; tablet setup: "Alamat login (Keycloak)", "Kode organisasi" = realm id | `admin.id.ts:311-324`, `onboard.id.ts:28-29`, `strings.dart:67-71`, `users.id.ts:163` | **Wrap.** Say "login terpisah"; make the org code a short human code or put it in the QR. |
| Adding a client company with its own login = `./new-realm.sh` + editing `.env` + `make up` | `docs/runbook.md:304-312` | Out of reach for Pak Agus; must be done by whoever hosts GARDA. Say so in the UI ("Hubungi pengelola server untuk login terpisah") instead of naming variables. |
| Password policy, token lifetimes, rotating the admin-API secret: console or `kcadm.sh` only | `docs/runbook.md:231-233,252` | Fine for an operator; never surfaced in the UI. OK. |

Recommendation: Pak Agus should never see the word "Keycloak" or "realm". The only Keycloak screens he should meet are the login, password and authenticator pages, themed as GARDA and in Indonesian.

---

## Onboarding wizard assessment

**Exists?** Yes, twice:

1. **Welcome card** (empty organisation) → button "Mulai pengaturan terpandu", lists **6** steps: lokasi, satpam & PIN, jadwal, rute & QR, tablet, peringatan (`ux.id.ts:60-64`, seen live).
2. **Panduan pengaturan** (`/setup`, sidebar "Panduan pengaturan"): a checklist of the same **6** steps with live status ("8 satpam · 1 belum punya PIN") and a "next step" button (`web/src/hooks/useSetupProgress.ts:50-80`, seen live).
3. **Pengaturan terpandu** (`/setup/wizard`): an accordion of **7** steps: perusahaan klien, lokasi, rute patroli, satpam & PIN, tablet, cetak QR, **patroli uji coba** (`web/src/pages/Onboarding.tsx:40-46`, seen live). It watches for the tablet approval and the test patrol by itself, which is excellent.

**Is it enough?** It covers the order site → guard → QR → tablet → test patrol well. The weak points:

- **Two flows, two step lists, near-identical names** ("Panduan pengaturan" vs "Pengaturan terpandu"; the sidebar also has "Pengaturan"). Seen live on the sample data: the checklist says "5 dari 6", the dashboard says "Selesaikan setup 5/6", and the wizard says "**Pengaturan selesai**". The wizard has no schedule or alerts step; the checklist has no client or test-patrol step.
- **The wizard opens on "Perusahaan klien"** with an empty name field ([screenshot](reviewer-ux/web-wizard-client-first.png)). Most small Indonesian security firms guard sites *for* clients but will not understand "kelompokkan lokasi di bawah pelanggan" as step 1.
- **The welcome card promises "jadwal" and "peringatan"**, and its button opens the wizard, which skips both.
- **Missing steps an owner needs**:
  - "Pasang aplikasi di tablet": where to download the APK (no Play Store link or QR anywhere in the UI).
  - "Uji SOS": press SOS on the tablet and see the alert arrive on his own phone. SOS is the feature he is buying.
  - "Tambahkan supervisor Anda" (a Users step). Today supervisors are only mentioned in the alerts step.
  - Notification setup when channels are not configured ends in "Minta operator platform untuk mengaturnya" (`patrol2.id.ts:205`), which is a dead end if he *is* the operator.
- **"Sekitar 15 menit"** (`ux.id.ts:63`) is optimistic when step 5 needs a tablet in hand, an account, a password typed on the tablet, and an approval.

**Proposal**: one wizard, named **"Mulai di sini"**, with 7 steps: 1 Lokasi (with an optional "milik klien?" question), 2 Satpam & PIN, 3 Rute & cetak QR, 4 Pasang & sambungkan tablet (QR pairing), 5 Patroli uji coba, 6 Peringatan WhatsApp + uji SOS, 7 Jadwal shift. Drop the separate checklist page, and keep the sidebar progress card linking to the wizard.

---

## Settings-page overhaul proposal

**Count today** (seen live):

- As **admin**: 6 sections: Lokasi, Perusahaan klien, Tablet, Aturan peringatan, Riwayat notifikasi, Pengaturan seluruh instalasi (info only). (`web/src/pages/Settings.tsx:39-50`)
- As **platform-admin** (an owner who self-hosts holds both): +5 sections: Kanal pengiriman, Alert operasional, Log alert operasional, Cadangan data, Status sistem. **11 in total.**
- Lokasi form: **10 fields** (name, client ID, time zone, address, clock window, late grace, early-out grace, absent-after, tablet auto-lock, notification language), plus "Perusahaan klien" when that feature is on (`web/src/pages/settings/SiteModal.tsx:25-29,141-184`).
- Kanal pengiriman: **10 fields** (SMTP host/port/user/password/from; WhatsApp API URL/token/phone-number ID/template name/template language) (`id.ts:401-412`).
- Each active tablet row: Ubah, Cabut, Reset ke pending, plus Sehat/Online/Push badges.

**What Pak Agus actually needs**: add and edit a site (name, address, WIB/WITA/WIT), approve or remove a tablet, choose who gets WhatsApp alerts. Everything else has good defaults or belongs to whoever runs the server.

**Main view** (no heading, 4 cards):

| Card | Contents |
|---|---|
| Lokasi | Name, address, **zona waktu as WIB/WITA/WIT**. The four tolerance numbers shown as one readable sentence ("Telat setelah 5 menit, dianggap tidak hadir setelah 30 menit") with an "Ubah" link. |
| Tablet pos jaga | Waiting for approval (Setujui/Tolak), active tablets with a single status word ("Tersambung" / "Tidak tersambung 2 jam"), Cabut. **"Tambah tablet" = show a pairing QR.** |
| Siapa dapat peringatan | Per event, recipient WhatsApp numbers and emails, plus a "Kirim uji" button. A warning when no one gets SOS. |
| Pengguna | Shortcut to "Pengguna & akses" (supervisors, HR, client). |

**Behind "Lanjutan"** (collapsed):

- Lokasi: client ID, notification language, tablet auto-lock, clock window, early-out grace, the exact tolerance minutes.
- Perusahaan klien (only for firms serving several clients; hide entirely when `clients_disabled`).
- Riwayat notifikasi (sent/failed log; surface failures on the dashboard instead).
- Tablet: Reset ke pending → "Minta persetujuan ulang", health details, push state, tablet accounts.

**Behind "Pengelola server"** (a separate area for platform-admin, not inside Pak Agus's Settings):

- Cara kirim peringatan (SMTP and WhatsApp Cloud API fields), Peringatan sistem + riwayatnya, Cadangan data, Status sistem & pembaruan.
- For a self-hosting owner, replace raw WhatsApp Cloud API setup with a guided "Sambungkan WhatsApp" flow, or offer a hosted relay so he only enters a phone number.

---

## The 10 UX fixes that would most move the needle

Ordered by "removes a reason to abandon the product".

1. **Theme the Keycloak login, password and authenticator pages as GARDA, in Bahasa Indonesia by default**, and explain the authenticator step before it appears. (`infra/keycloak/realm-template.json`, `infra/scripts/keycloak-config.sh`)
2. **Make WhatsApp alerts work without Meta setup knowledge**: a guided "Sambungkan WhatsApp" wizard with screenshots, or a hosted relay, plus a "Kirim uji" that tells him in plain words what is wrong. (`web/src/pages/settings/ChannelsTab.tsx`, `admin.id.ts:259-264`)
3. **Merge "Panduan pengaturan" and "Pengaturan terpandu" into one wizard** ("Mulai di sini") that starts at Lokasi and includes tablet install, a test patrol, a WhatsApp/SOS test and schedules. Show a skeleton instead of a wrong count while loading. (`web/src/pages/Setup.tsx`, `web/src/pages/Onboarding.tsx`, `web/src/hooks/useSetupProgress.ts`)
4. **Pair tablets with one QR** generated by "Tambah tablet": it carries server, org code and credentials. Remove "Kode organisasi"/"Alamat login (Keycloak)" from the tablet screen and add an APK download QR. (`web/src/pages/settings/DeviceAccounts.tsx`, `mobile/lib/features/setup/setup_screen.dart`)
5. **Fix the 360 px dashboard SOS banner overlap** and let the "Perlu tindakan" rows wrap instead of truncating. (`web/src/components/SosBanner.tsx:243-261`, `web/src/pages/Dashboard.tsx`)
6. **Replace the patrol jargon in one sweep**: SLA → batas waktu, checkpoint → titik, KPI → nilai kinerja, Roster → jadwal mingguan, Log audit → Riwayat perubahan, Online/Offline → Tersambung, Amandemen → Koreksi. Add each to the glossary ban list so it stays fixed. (`docs/glossary.md`, `web/src/i18n/glossary.test.ts`, `mobile/test/glossary_test.dart`)
7. **Split Settings into "Pengaturan" (4 cards) and "Pengelola server"**, with "Lanjutan" folds as proposed above. Rename "Reset ke pending" and move it into Lanjutan. (`web/src/pages/Settings.tsx:39-50`, `DevicesTab.tsx:306,336`)
8. **Remove every reference to runbooks, env variables and Keycloak from UI copy**: `VENDOR_REALM`, `PLATFORM_ADMIN_REALMS`, `docs/runbook.md, bagian 2`, "runbook operasional", "worker", "bucket", "Menarik image". Replace them with "Hubungi pengelola server". (`admin.id.ts:302,311-324`, `onboard.id.ts:28-29`, `system.id.ts:9-58`, `id.ts:427`)
9. **Guard app: one theme, one label per action.** Make the home screen say "Mulai patroli" once, give the "Hari ini" card a real empty state, and use a light (or sun-readable high-contrast) theme on all screens. Fall back to an Indonesian message instead of raw server English. (`mobile/lib/features/home/home_screen.dart:251,316,442-450`, `mobile/lib/l10n/strings.dart:22-26`)
10. **Turn the dead ends into buttons**: "Hapus semua shift mendatang lalu nonaktifkan" when a site cannot be deactivated; "Buka pengaturan kamera" when the camera is denied; "Buat paket bukti baru" after the not-kept error; show WIB/WITA/WIT instead of `Asia/Jakarta` everywhere. (`errors.ts:231-234`, `strings_patrol.dart:33`, `web/src/pages/settings/SitesTab.tsx`, `web/src/lib/time.ts`)
