# Panduan operator dan perawatan

Untuk orang yang menjalankan server GARDA sehari-hari. Bukan developer. Ditulis
supaya tetap berguna jam 11 malam ketika ada yang rusak.

Detail teknis mendalam ada di [runbook operasi](ops/README.md) — panduan ini
menunjuk ke halaman yang tepat dan menjelaskan, dengan kata-kata biasa, apa yang
Anda cari. Versi bahasa Inggris: [operator-guide.md](operator-guide.md).

## 1. Monitoring — "sudah hijau?"

**Tempat pertama yang dilihat:** masuk ke aplikasi web dan buka *Settings →
System status*. Halaman ini memberi tahu:

- Versi yang sedang berjalan, dan apakah ada rilis baru yang sudah diterbitkan.
- Apakah backup harian sudah berjalan dan kapan.
- Apakah salinan off-site sudah berjalan dan kapan.
- Apakah pengecekan integritas off-site bulanan lulus.

Anda butuh peran `platform-admin` untuk melihatnya ([Keycloak](ops/keycloak.md#the-operator-role-platform-admin)).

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
[Monitoring](ops/monitoring.md).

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
[*Data retention*](ops/security.md#data-retention-and-personal-data-be-s9-uu-pdp-272022)).

**Yang perlu diperhatikan.** *Settings → System status* menulis "Up to date"
kalau dump harian dan salinan off-site keduanya berjalan dalam 26 jam
terakhir. Kalau salah satu "Overdue" atau merah, dasbor *Jobs, backups,
certificates* di Grafana memberi tahu job mana yang gagal; lalu ikuti §6 di
bawah.

Detail lengkap — tata letak tabel, enkripsi saat disimpan, LUKS, isi dalam
restic: [Backups](ops/backups.md).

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
[*Full restore drill*](ops/backups.md#full-restore-drill-disaster-recovery--4-h).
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
[Releases](ops/releases.md).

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

Yang Anda lihat → hal pertama yang dicek → kapan minta bantuan: tabel gejala di
[docs/ops/troubleshooting.md](ops/troubleshooting.md) (bahasa Inggris). Yang paling sering: stack
tidak mau start setelah reboot, browser memperingatkan sertifikat, tidak bisa login / "invalid
redirect uri", scan QR ditandai (`qr_invalid`, `qr_unsigned`, `qr_stale`), backup harian
terlewat, alert off-site backup, halaman lambat / 429, tidak ada notifikasi, "device pending" di
tablet baru, sertifikat akan kadaluarsa.

---

**Kalau tidak ada di panduan ini yang cocok dengan yang Anda lihat:** ambil
screenshot error, tarik `docker compose logs <service> --tail 200` untuk
service yang terlihat bermasalah, lalu buka GitHub Issue (SUPPORT.md di atas).
