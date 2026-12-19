# Panduan operator dan perawatan

Untuk orang yang menjalankan server GARDA sehari-hari. Bukan developer. Ditulis
supaya tetap berguna jam 11 malam ketika ada yang rusak.

Detail teknis mendalam ada di [runbook operasi](runbook.md) — panduan ini
menunjuk ke halaman yang tepat dan menjelaskan, dengan kata-kata biasa, apa yang
Anda cari. Versi bahasa Inggris: [operator-guide.md](operator-guide.md).

## 1. Monitoring — "sudah hijau?"

**Tempat pertama yang dilihat:** masuk ke aplikasi web dan buka *Settings →
System status*. Halaman ini memberi tahu:

- Versi yang sedang berjalan, dan apakah ada rilis baru yang sudah diterbitkan.
- Apakah backup harian sudah berjalan dan kapan.
- Apakah salinan off-site sudah berjalan dan kapan.
- Apakah pengecekan integritas off-site bulanan lulus.

Anda butuh peran `platform-admin` untuk melihatnya ([runbook §2](runbook.md#2-keycloak-users-roles-mfa)).

**Tampilan lebih dalam (Grafana).** Di server, Grafana ada di
`http://127.0.0.1:3001`. Ia terikat ke localhost, jadi dari laptop buka SSH
tunnel dulu:

```sh
ssh -L 3001:127.0.0.1:3001 <server-anda>
```

Lalu buka `http://127.0.0.1:3001` di browser. Folder *GARDA* punya tiga
dasbor:

- **Overview** — SOS, notifikasi, lalu lintas API.
- **Jobs, backups, certificates** — apakah pekerjaan tadi malam lulus?
- **Host & containers** — CPU, memori, disk.

Patokan: panel hijau, waktu "last success" baru-baru ini, tidak ada banner
alert merah di atas. Kalau salah satunya tidak beres, lihat §6 di bawah.

**Alert e-mail.** Kalau installer sudah mengisi `ALERT_EMAIL_TO`, Alertmanager
juga mengirim e-mail ke Anda saat ada yang rusak. Alert kritis diulang tiap
jam sampai masalah teratasi. Arti tiap alert dan apa yang dicek pertama:
[katalog alert](alerts.md) (bahasa Inggris). Nama metrik:
[runbook §8](runbook.md#8-monitoring-inf-m1m2-be-o1).

## 2. Cadangan (backup) — apa yang berjalan, di mana filenya

**Dump harian otomatis.** Setiap hari pada `BACKUP_HOUR` zona `BACKUP_TZ`
(default: 02:00 Asia/Jakarta) worker membuat dump kedua database (data
aplikasi dan database login Keycloak) ke bucket MinIO `MINIO_BUCKET_BACKUPS`.
Disimpan **35 hari** secara default (`BACKUP_RETENTION_DAYS`).

**Salinan off-site otomatis.** Setiap malam pada `OFFSITE_SCHEDULE` (default
03:30) container `backup-offsite` menyalin bucket backup **dan** bucket foto
**dan** paket konfigurasi (`.env`, sertifikat TLS, berkas realm Keycloak) ke
disk off-site (`OFFSITE_BACKUP_REPO`), dienkripsi dengan
`OFFSITE_RESTIC_PASSWORD`. Disimpan **30 harian + 12 bulanan**.

**Tombol manual.** *Settings → Backups → Back up now* memicu dump sesuai
permintaan (peran `platform-admin`).

**Perkiraan ukuran.** Panduan kasar: dump harian membesar seiring jumlah guard,
catatan absensi dan insiden — beberapa ratus MB untuk vendor kecil. Bucket
foto biasanya angka terbesar; ia terus tumbuh sampai pekerjaan retensi
menghapus bukti lama (lihat
[runbook §10 *Data retention*](runbook.md#10-security-settings-audit-log-and-limits-be-s)).

**Yang perlu diperhatikan.** *Settings → System status* menulis "Up to date"
kalau dump harian dan salinan off-site keduanya berjalan dalam 26 jam
terakhir. Kalau salah satu "Overdue" atau merah, dasbor *Jobs, backups,
certificates* di Grafana memberi tahu job mana yang gagal; lalu ikuti §6 di
bawah.

Detail lengkap — tata letak tabel, enkripsi saat disimpan, LUKS, isi dalam
restic: [runbook §5](runbook.md#5-backups-and-restore-nfr-07-inf-b1b6).

## 3. Latihan restore — jalankan sebulan sekali

Backup yang belum pernah diuji bukan backup. Jalankan latihan otomatis sebulan
sekali. **Data live tidak disentuh.**

Di server, dari folder `infra/`:

```sh
make restore-drill
```

Perintah ini mengambil snapshot off-site terbaru, me-restore kedua database ke
container Postgres sekali pakai (tanpa jaringan, langsung dihapus setelahnya)
dan mencetak jumlah baris di sebelah jumlah baris live.

- **Lulus** — mencetak `restore drill passed` dan exit 0. Kedua database
  ter-restore; jumlah baris mendekati live. Selesai.
- **Gagal** — perlakukan sebagai backup gagal. Baca `docker compose logs
  backup-offsite notification-worker`, lalu `make offsite-check`, lalu
  `make offsite-backup`, lalu jalankan latihan lagi.

Catat tanggal, nama file dump dan hasilnya di log operasi Anda.

**Latihan pemulihan bencana penuh.** Berbeda dan lebih berat: install di
mesin cadangan dari nol, restore semuanya, jalankan stack, login. Lakukan
**sekali per kuartal** dan sebelum go-live. Langkah per langkah:
[runbook §5 *Full restore drill*](runbook.md#full-restore-drill-disaster-recovery--4-h).
Target: layanan kembali dalam 4 jam; paling banyak satu hari data hilang.

## 4. Upgrade — aman vs butuh jendela perawatan

Update dependensi GARDA (kecil, bulanan) datang sebagai **pull request
Dependabot** di GitHub. Aturan main dan proses lengkap:
[docs/maintenance.md](maintenance.md).

| Yang Anda lihat | Itu apa | Tindakan |
|---|---|---|
| PR Dependabot berjudul "Bump the … group", semua centang hijau | Update minor/patch aman | Klik **Merge pull request → Confirm**. |
| PR Dependabot dengan centang merah | Build atau test rusak | Jangan di-merge. Tulis komentar `@dependabot close`, atau minta developer memperbaikinya. |
| Update Keycloak, Postgres major, Node/React/Flutter major | Perlu jendela perawatan | Ikuti daftar upgrade terencana di [docs/maintenance.md](maintenance.md). Jangan pernah Senin pagi. |

**Men-deploy rilis ke server.** Saat ini deploy sebenarnya berjalan di server
dari command line:

```sh
cd /opt/securepatrol/infra
scripts/deploy.sh vX.Y.Z   # atau commit id penuh
```

Script ini membuat backup kedua database lebih dulu dan mencetak perintah
rollback kalau ada yang salah. Langkah lengkap, termasuk rollback:
[runbook §7](runbook.md#7-releases-deploys-and-rollback-inf-c1c2c5-inf-m4).

Tombol *Apply update* di dalam aplikasi (TAQ-37 Part 2) sedang dibangun dan
akan muncul di *Settings → System status* ketika rilis. Sampai itu terjadi,
*System status* hanya untuk membaca — ia memberi tahu versi berjalan dan
rilis terbaru, Anda tetap menjalankan `deploy.sh` di server.

**Kapan dijalankan.** Pada jam kerja (WIB), dengan orang kedua siap di chat.
Jangan pada saat pergantian shift. Jangan kalau *Settings → System status*
menunjukkan backup merah — perbaiki backup dulu, baru upgrade.

## 5. Kontak support — siapa dihubungi kapan

Anda menjalankan server sendiri. Support GARDA hanya mencakup **bug produk**.

Lihat [SUPPORT.md](../SUPPORT.md) untuk kebijakan lengkap. Ringkasan untuk
operator:

- **Jendela respons:** jam kerja, **WIB (UTC+07:00), Senin sampai Jumat,
  09:00 – 18:00.** Buka issue di luar jam itu juga; akan diambil hari kerja
  berikutnya.
- **Masuk cakupan:** bug di backend, web dashboard atau aplikasi tablet GARDA.
- **Tidak masuk cakupan:** server itu sendiri, Docker, jaringan, backup,
  restore, upgrade, perpanjangan sertifikat, perubahan admin Keycloak. Itu
  milik Anda — panduan ini dan runbook adalah caranya.
- **Tim GARDA tidak SSH ke server Anda.** Kredensial root, kunci backup dan
  kunci signer tetap bersama Anda.
- **Cara membuka laporan bug:** GitHub Issue di
  [mikbalt/garda-secure](https://github.com/mikbalt/garda-secure/issues/new),
  dengan versi (bagian bawah *Settings → System status*), langkah reproduksi,
  dan log backend/web di sekitar kegagalan.
- **Isu keamanan:** buka security advisory privat di repo yang sama.

## 6. Troubleshooting — 10 gejala teratas

Tiap baris: yang Anda lihat → hal pertama yang dicek → kapan minta bantuan.

| Gejala | Hal pertama yang dicek | Kapan eskalasi |
|---|---|---|
| **Stack tidak mau start setelah reboot** | `cd /opt/securepatrol/infra && docker compose ps` — ada container `Exit` atau `Restarting`? Lalu `make preflight`; ia mencetak setiap syarat yang gagal. | Kalau preflight hijau tapi tetap tidak naik: buka GitHub Issue dengan `docker compose logs <service>`. |
| **Browser memperingatkan sertifikat** | CA server belum di-install di perangkat ini. Ikuti [docs/tls-ca.md](tls-ca.md) untuk Windows / macOS / Firefox. Di tablet, CA sudah di-bake ke APK — install ulang APK. | Kalau semua perangkat sudah percaya CA dan peringatan tetap muncul, leaf server kemungkinan sudah kadaluarsa: [runbook §6 *Rotate the leaf*](runbook.md#rotate-the-leaf-automatic-and-manual). |
| **Tidak bisa login / "invalid redirect uri"** | Di server, `cd /opt/securepatrol/infra && make keycloak-config`. Ia menerapkan ulang setelan Keycloak dan biasanya memperbaikinya. | Kalau perintah itu gagal, lihat [runbook §11 *Troubleshooting*](runbook.md#11-troubleshooting). |
| **Scan QR tablet gagal: `qr_invalid`, `qr_unsigned`, `qr_stale`** | Stiker checkpoint lama, dikopi, atau dicetak sebelum *Regenerate QR codes* terakhir. Cetak ulang lembar QR rute dari aplikasi web. | Tidak pernah — perbaikannya cetak ulang. |
| **Backup harian terlewat (`ops_backup_failed` atau "Overdue" merah di System status)** | `cd /opt/securepatrol/infra && make logs` — lihat baris notification-worker untuk error `pg_dump`. Biasanya: disk MinIO penuh, atau `BACKUP_TIMEOUT` terlalu pendek. Kosongkan ruang, coba ulang dari *Settings → Backups → Back up now*. | Kalau dua malam berturut-turut terlewat, buka GitHub Issue. |
| **Alert off-site backup** | `docker compose logs backup-offsite` — apakah disk ter-mount? `OFFSITE_BACKUP_REPO` terjangkau? Coba `make offsite-backup` manual. | Kalau disk off-site itu sendiri mati, ganti ke disk cadangan dan jalankan `make offsite-backup`. |
| **Halaman lambat / 429 "rate limited"** | Di server, Grafana *Overview* → API request rate. Satu client berulah, atau `RATE_LIMIT_*` terlalu rendah untuk trafik nyata ([runbook §10](runbook.md#10-security-settings-audit-log-and-limits-be-s)). | Kalau semua halaman lambat: `docker stats` untuk tekanan memori, `df -h` untuk disk penuh. Lalu GitHub Issue. |
| **Tidak ada notifikasi masuk (e-mail / WhatsApp)** | *Settings → Notification log* — ada baris dengan error? Aturan ada untuk site yang tepat? Worker `/health` (`:9091`) hijau di Grafana? | Kalau worker sehat dan log mencatat "sent" tapi email tidak sampai, provider SMTP/WhatsApp menolak — cek dashboard provider. |
| **"Device pending" di tablet baru** | *Settings → Devices* → setujui perangkat. | Tidak pernah. |
| **Sertifikat akan kadaluarsa (`CertificateExpiresSoon` alert, 21 hari lagi)** | Rotasi otomatis oleh systemd timer `garda-certs-renew.timer`. Cek: `sudo systemctl status garda-certs-renew.timer`. Kalau timer aktif dan sehat, tidak perlu lakukan apa-apa — ia memperbarui dalam jendela 21 hari. Dorongan manual kalau perlu: `make certs-renew`. | Kalau `nginx -t` gagal setelah renew, rollback: `make certs-restore-previous`. Pemulihan box terkunci: [runbook §6 *Recover a locked-out box*](runbook.md#recover-a-locked-out-box). |

Daftar gejala yang lebih panjang — Keycloak, foto, tenancy, error tablet:
[runbook §11](runbook.md#11-troubleshooting).

---

**Kalau tidak ada di panduan ini yang cocok dengan yang Anda lihat:** ambil
screenshot error, tarik `docker compose logs <service> --tail 200` untuk
service yang terlihat bermasalah, lalu buka GitHub Issue (SUPPORT.md di atas).
