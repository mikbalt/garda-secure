# Memeriksa bahwa catatan Anda tidak diubah

*English: [chain-verification.md](chain-verification.md)*

GARDA menyimpan setiap catatan absensi, scan patroli, dan insiden sebuah lokasi dalam satu rantai. Setiap entri
memuat sidik jari (hash) dari catatannya dan dari entri sebelumnya, jadi mengubah atau menghapus apa pun akan
memutus rantai sejak titik itu. Sebuah **signer** terpisah juga menandatangani entri terbaru setiap lokasi, dengan kunci
yang tidak bisa dijangkau aplikasi GARDA. Semua ini bisa Anda periksa sendiri dengan alat `garda-verify`, tanpa harus
percaya begitu saja pada vendor.

## Yang Anda perlukan

1. **Sidik jari (fingerprint) kunci signer.** 64 karakter. Anda menerimanya saat sistem dipasang (di atas kertas atau langsung).
   Simpan di tempat yang tidak bisa diubah vendor. Hanya ini yang harus Anda pegang sendiri: dengan ini tanda tangan palsu tidak berguna.
2. **Bundel ekspor** untuk lokasi dan tanggal yang ingin diperiksa (file `.zip`). Minta ke administrator GARDA Anda; admin atau supervisor
   juga bisa mengunduhnya (`GET /api/v1/sites/<lokasi>/chain/export?from=2026-11-01&to=2026-11-30`).
   Bundel berisi teks catatan, jadi perlakukan seperti catatannya sendiri.
3. **`garda-verify`**, satu file kecil untuk Linux, macOS, atau Windows. Tanpa instalasi, tanpa internet, tanpa akun. Alat ini hanya membaca bundel.

## Menjalankan

```
garda-verify --pin <fingerprint> --expect-from 2026-11-01 --expect-to 2026-11-30 garda-chain-1234abcd-2026-11-01_2026-11-30.zip
```

Selalu isi `--expect-from` dan `--expect-to` (hari pertama dan hari terakhir yang Anda minta, menurut zona waktu lokasi).
Tanpa keduanya, alat hanya tahu rentang yang **dikatakan** oleh pembuat bundel, lalu alat berakhir dengan `RANGE NOT AUTHENTICATED` (kode 11), tidak pernah `VALID`.
Pakai tanggal akhir yang sudah lewat minimal sehari: bundel harus berakhir di tanda tangan yang dibuat setelah rentang Anda, jadi rentang yang diharapkan
berakhir hari ini atau lebih lambat tidak akan pernah lolos (tanda tangan tidak bisa dibuat setelah hari ini berakhir). Hanya bila Anda benar-benar tidak bisa menyebut rentang,
tambahkan `--no-range-check`: hasilnya ditulis `VALID (range not checked)`.

| Hasil | Kode keluar | Artinya |
|---|---|---|
| `VALID` | 0 | Entri di bundel tersambung satu sama lain, catatan yang dibawanya cocok dengan entrinya, dan tanda tangannya asli serta cocok dengan rantai. Baca "Yang TIDAK dibuktikan VALID" di bawah sebelum Anda mengandalkannya. |
| `BROKEN` (catatan atau rantai) | 1 | Sebuah catatan atau entri diubah, dihapus, atau dipindah urutannya. Keluaran menyebut yang **pertama**: nomor urut, jenis (`attendance`, `scan`, `incident`, `incident_amendment`), id catatan, dan alasannya. |
| *(salah pemakaian)* | 2 | Argumen salah, misalnya tanpa `--pin`. |
| masalah bundel | 3 | File bukan bundel GARDA, rusak, tidak cocok dengan hash file-nya sendiri, atau rentangnya tidak sesuai dengan entrinya. (Hash file hanya menangkap kerusakan dan suntingan sembarangan.) |
| `BROKEN` (tanda tangan) | 4 | Tanda tangan tidak sah, kunci penanda tangan bukan yang Anda pin (**fingerprint salah**), atau rantai tidak lagi cocok dengan yang ditandatangani signer (masa lalu ditulis ulang). |
| `UNSIGNED` | 5 | Rantai punya entri tetapi belum ada tanda tangan sama sekali. Tidak ada yang menjangkarkannya. |
| `STALE` | 6 | Ada entri setelah tanda tangan terbaru, dan tanda tangan itu lebih tua dari `--max-age` (bawaan 26 jam). Biasanya signer berhenti. Ini bukan bukti manipulasi; tanyakan ke vendor. |
| `UNSIGNED TAIL` | 7 | Entri terakhir di bundel datang setelah tanda tangan terbaru, jadi belum ada tanda tangan yang menjamin. Bundel yang dipotong pendek tampak persis seperti ini. Sejak D-075 ekspor meminta signer menandatangani kepala rantai terbaru lebih dulu, jadi bundel yang jujur berakhir di tanda tangan dan kode ini **jarang**: artinya signer tidak menjawab atau menolak (keluaran dan `manifest.json` menyebut alasannya: `signing`, `signing_reason` = `signer_unreachable`, `signer_refused`, `signer_unconfigured` atau `signer_error`), atau ada entri yang dibuat beberapa detik terakhir. Ekspor lagi setelah signer sehat. **Tidak valid.** |
| `UNVERIFIED RECORDS` | 8 | Sebuah catatan di bundel dikatakan berubah lagi, dan entri yang mengubahnya tidak ada di bundel, jadi isinya tidak bisa diperiksa. Sejak D-075 ekspor diteruskan sampai tanda tangan pertama (atau ujung rantai) yang mencakup setiap entri perubahan, jadi untuk ekspor yang jujur ini tidak lagi terjadi; kode ini tinggal untuk bundel yang dipotong, atau yang label "superseded"-nya tidak dibuktikan apa pun di bundel. `--allow-unverified-records` mengubah jawabannya menjadi kode 12 (`UNVERIFIED RECORDS ACCEPTED`), yang **tetap tidak valid**: keluaran menyebut berapa entri, dan berapa persen, yang tidak diperiksa. |
| `NO ENTRIES` | 9 | Bundel tidak punya entri. Ini tidak membuktikan apa pun tentang rentangnya: tanda tangan tidak bisa menunjukkan bahwa sebuah lokasi tidak punya entri. **Tidak valid.** |
| `RANGE MISMATCH` | 10 | Bundel tidak mencakup rentang yang Anda isi di `--expect-from` / `--expect-to`: dibuat untuk tanggal lain, mulai dari tanda tangan yang dibuat setelah rentang Anda dimulai, atau tanda tangan terbarunya lebih tua dari akhir rentang Anda. **Tidak valid.** |
| `RANGE NOT AUTHENTICATED` | 11 | Rantai dan tanda tangan benar, tetapi Anda tidak mengisi `--expect-from` / `--expect-to`, jadi rentangnya hanya kata pembuat bundel (bundel yang dipotong di tanda tangan lama, dimulai terlambat, atau bundel lama yang asli tampak sama). Isi rentangnya, atau terima dengan sadar lewat `--no-range-check` (kode 0, ditulis `VALID (range not checked)`). **Tidak valid.** |
| `UNVERIFIED RECORDS ACCEPTED` | 12 | Seperti 8, tetapi Anda memakai `--allow-unverified-records`. Sengaja bukan kode 0: opsi yang ditambahkan karena kebiasaan tidak boleh mengubahnya jadi lolos. |
| `ANCHOR MISMATCH` | 13 | Bundel bertentangan dengan email anchor yang Anda berikan lewat `--anchor`: entri pada nomor itu berbeda (masa lalu ditulis ulang), rantai sekarang lebih pendek daripada dulu, atau anchor itu milik lokasi lain, sudah disunting, atau ditandatangani kunci yang tidak Anda pin. **Tidak valid.** |
| `ANCHOR NOT COVERED` | 14 | Isi bundel benar, tetapi bundel tidak sampai ke entri anchor (dibuat untuk hari yang lebih awal atau lebih akhir). Ekspor rentang yang memuat tanggal anchor. **Tidak valid.** |

Selain hasil, alat menampilkan kapan tanda tangan terbaru dibuat dan kapan bundel diekspor (menurut jam pembuat bundel), dan memberi peringatan bila bundel lebih tua dari `--max-age`: bundel lama tetap "valid" untuk isinya, tetapi tidak berkata apa-apa tentang kejadian sesudahnya. Opsi lain: `--json` (hasil untuk mesin), `--max-age 48h` (atau `0` untuk mematikan pemeriksaan ini), `--trust-first-use`
(menerima kunci pertama di bundel bila Anda tidak punya fingerprint; lebih lemah karena bundel menjamin dirinya sendiri).

**Catatan hari ini.** Ekspor ditandatangani saat dibuat, jadi menjamin entri sampai saat itu. Rentang yang belum berakhir
(`--expect-to` hari ini) tidak bisa diautentikasi, karena tidak ada tanda tangan yang menjamin entri sesudahnya: alat menjawab `RANGE MISMATCH` (kode 10).
Periksa sehari setelah harinya lewat (ekspor lagi setelah tengah malam: kepala rantai barunya ditandatangani setelah hari itu berakhir), atau pakai `--no-range-check` dengan sadar.

Catat **sha256 bundel** yang ditampilkan alat. Jika nanti Anda menerima rentang yang sama, hash yang sama berarti bundel yang sama.

## Email anchor harian

Sekali sehari, mulai pukul 06.00 waktu lokasi, GARDA dapat mengirim **anchor** sebuah lokasi ke alamat yang Anda pilih: kepala rantai
catatan terbaru yang sudah ditandatangani (lokasi, nomor entri, hash, waktu tanda tangan, sidik jari kunci signer, tanda tangan).
Itu salinan yang tinggal di kotak surat Anda, di luar server. Hanya lewat email. Nyalakan di *Pengaturan -> Aturan peringatan ->
Email anchor harian*, per lokasi.

**Simpan email-emailnya** (satu folder di kotak surat sudah cukup). Untuk membandingkan kelak:

1. Minta bundel ekspor lokasi itu yang memuat **tanggal yang disebut email pada petunjuk pemeriksaannya**: hari catatan yang
   di-anchor dimasukkan. Itu belum tentu tanggal emailnya: di lokasi yang sepi, catatan terakhir bisa beberapa hari lebih tua. (Email
   dengan `PERINGATAN` hanya bisa menyebut hari entri itu ditandatangani, dan menyatakannya.)
2. Simpan email sebagai berkas (`.eml`, "unduh asli"), atau salin teksnya dari `-----BEGIN GARDA ANCHOR-----` sampai
   `-----END GARDA ANCHOR-----` ke berkas teks.
3. Jalankan (ini perintah yang ada di email):

```
garda-verify --pin <fingerprint> --no-range-check --anchor anchor.eml garda-chain-...zip
```

**Pemeriksaan lolos hanya jika keduanya muncul:** `RESULT: VALID (range not checked)` **dan** `Anchor ... MATCH`. Salah satu saja
tidak cukup: rantai yang rusak sesudah entri anchor mencetak `MATCH` dan `RESULT: BROKEN`.

**Apa yang diperiksa, dan apa yang tidak.** `MATCH` menunjukkan bahwa rantai sampai nomor entri di email adalah rantai yang ada saat
email dikirim. `MATCH` tidak memeriksa catatan yang lebih lama: ekspor dimulai dari tanda tangan sebelum hari pertamanya, dan hanya
catatan di dalamnya yang dicocokkan dengan hash-nya. Catatan dari hari sebelumnya yang diubah di basis data lolos dari perintah di atas.

**Untuk memeriksa catatan yang lebih lama,** minta ekspor yang **mulai dari hari catatan itu dimasukkan dan berakhir pada tanggal yang
disebut email**, lalu jalankan perintah yang sama; hasilnya harus lolos dengan cara yang sama. Satu ekspor mencakup paling banyak
93 hari. Untuk periode yang lebih panjang, ambil ekspor sebanyak yang diperlukan tanpa ada hari yang terlewat (mulai tiap ekspor pada
hari terakhir ekspor sebelumnya): yang memuat tanggal di email diperiksa dengan perintah di atas, yang lain tanpa `--anchor`
(`garda-verify --pin <fingerprint> --no-range-check older.zip`), dan semuanya harus berbunyi `RESULT: VALID (range not checked)`.
Hanya ekspor yang sampai ke entri di email yang dibandingkan dengan email itu, dan alat ini tidak memeriksa apakah dua ekspor
tersambung.

Koreksi yang dibuat lewat GARDA ditambahkan sebagai entri baru sesudah entri di email, sehingga tidak mengubah `MATCH`.

Untuk sekaligus membuktikan suatu periode, ganti `--no-range-check` dengan tanggalnya, misalnya:

```
garda-verify --pin <fingerprint> --expect-from 2026-11-01 --expect-to 2026-11-30 --anchor anchor.eml garda-chain-...zip
```

Rentang yang diharapkan hanya bisa lolos bila bundel memuat tanda tangan yang dibuat **setelah** `--expect-to` berakhir. Di lokasi yang
tidak mencatat apa pun sesudahnya, tanda tangan seperti itu tidak ada dan jawabannya `RANGE MISMATCH` walaupun anchor berbunyi `MATCH`:
akhiri rentang sehari lebih awal, atau pakai `--no-range-check`. Dengan rentang yang diharapkan, baris lolosnya `RESULT: VALID`.

`--anchor` boleh diulang, satu untuk tiap email. Masing-masing dilaporkan di baris `Anchor` sendiri sebagai `MATCH`, `MISMATCH`,
`NOT COVERED`, atau `NOT CHECKED` (bundel tidak bisa dipakai, atau rantainya rusak pada atau sebelum entri anchor, sehingga kecocokan
tidak bisa dinyatakan). Pakai fingerprint yang Anda terima saat pemasangan, **bukan** yang tertulis di email.

Tambahannya: rantai absensi dan patroli Satpam yang dipotong, atau ditulis ulang sampai entri di email, **setelah email terkirim**,
bahkan oleh orang yang memegang kunci signer dan menandatanganinya lagi, tidak lagi cocok dengan email itu. Yang tidak dijamin:

* Catatan sesudah anchor terakhir yang Anda pegang tidak tercakup olehnya.
* Email yang tidak datang tidak membuktikan apa pun, tetapi layak ditanyakan: worker berhenti, gangguan email, atau ada yang mengubah
  penerima tampak sama. Hari tanpa catatan baru tetap mendapat email, dengan nomor entri yang sama.
* Email memberi tahu bila ada entri lebih baru daripada anchor yang belum ditandatangani (biasanya signer sedang mati).
* Bila basis data dipulihkan dari cadangan, catatan sesudah cadangan itu hilang dan anchor yang terkirim di antaranya menjadi
  `MISMATCH`. Itu benar: minta vendor menjelaskannya secara tertulis.
* Sebuah pesan bisa datang dua kali (server berhenti di antara menyerahkannya ke server email dan mencatatnya).
* Lokasi atau klien yang dinonaktifkan, atau penerima yang dihapus, tidak mendapat apa-apa, juga untuk email yang sudah menunggu
  dikirim ulang.
* Penerima hanyalah alamat email. **Menonaktifkan akun pengguna tidak menghentikan email**: hanya menghapus aturannya, atau
  menonaktifkan lokasi atau kliennya, yang menghentikan.
* Bila entri bertanda tangan tidak lagi ada di catatan seperti saat ditandatangani (dihapus atau diubah), email menyatakannya dengan
  `PERINGATAN`.
* Hari ketika worker server mati dari pukul 06.00 sampai tengah malam tidak mendapat email, dan tidak dikirim susulan.

## Arti hasil VALID

* Artinya: di bundel ini tidak ada entri yang diubah, dihapus, atau dipindah setelah ditandatangani, sejauh yang bisa ditunjukkan kunci signer dan rantai.
  Catatan yang diubah di database lalu disambung ulang agar tampak normal tetap ketahuan, karena tanda tangan masa lalu tidak lagi cocok.
* Catatan yang diubah **lewat aplikasi** (koreksi supervisor, absen pulang Satpam) bukan manipulasi: itu menambah entri baru dan entri lama tetap ada.
* Keadaan lama sebuah catatan tidak disimpan. Untuk catatan yang berubah lagi di dalam bundel, entri lamanya hanya diperiksa sebagai mata rantai.
* Jika kunci signer hilang atau bocor, vendor memulai epoch baru dan Anda harus mem-pin fingerprint baru (diberikan lagi secara langsung). Sampai itu, alat melapor kode 4.

## Yang TIDAK dibuktikan VALID

`VALID` adalah pernyataan kuat tentang entri yang ada di bundel. Itu bukan pernyataan tentang semua yang terjadi. Khususnya, `VALID` **tidak** membuktikan:

* **Bahwa tidak ada yang hilang.** Bundel yang berhenti lebih awal, atau membuang catatan terakhir, tetap bisa `VALID` bila berhenti tepat di sebuah tanda tangan.
  Isi `--expect-to` (alat lalu butuh tanda tangan yang dibuat *setelah* rentang Anda) dan periksa apakah jumlah entri masuk akal untuk periodenya.
  Entri setelah tanda tangan terbaru dilaporkan sebagai `UNSIGNED TAIL`, bukan valid.
* **Bahwa tanggalnya sesuai permintaan Anda.** Rentang yang tertulis di bundel adalah klaim pembuatnya. Hanya `--expect-from` dan `--expect-to` yang memeriksanya terhadap waktu tanda tangan.
* **Catatan yang berubah lagi di luar bundel.** Bundel diteruskan sampai entri yang mengubah catatannya, jadi ini hanya tersisa untuk bundel yang dipotong; isinya tidak diperiksa (kode 8 kecuali Anda memilih menerimanya).
* **Bahwa bundel masih terbaru.** Bundel lama yang asli tetap valid selamanya. Lihat "Exported" dan "newest signed head".
* **Bahwa tidak ada pihak dengan akses penuh ke server dan ke mesin signer yang bertindak.** Siapa pun yang menguasai host sebagai root *dan* volume kunci signer
  bisa menandatangani riwayat yang ditulis ulang. Yang membatasinya: mem-pin fingerprint, menyimpan bundel lama milik Anda sendiri, dan serah terima kunci di hadapan klien.
* **Bahwa lokasi tanpa entri memang tidak punya entri.** Bundel kosong adalah kode 9, bukan valid.
* **Bahwa tidak ada yang melihat datanya.** Setiap ekspor (bundel atau paket bukti) menulis satu baris ke log ekspor (siapa, lokasi, rentang, waktu, ukuran, cara penandatanganan), tetapi log itu ada di database yang sama dengan catatannya, dan tidak berkata apa-apa tentang apa yang dilakukan dengan berkasnya; bundel berisi data pribadi (termasuk data Satpam).
* **Bahwa hash file di manifest melindungi bundel.** Hash itu hanya menunjukkan kerusakan atau suntingan sembarangan. Yang melindungi adalah rantai dan tanda tangan.

## Pemeriksaan online (tanpa alat)

`GET /api/v1/sites/<lokasi>/chain/verify?from=2026-11-01&to=2026-11-30&pin=<fingerprint>` menjawab `{"valid": true, "valid_pinned": true, "summary": {...}, ...}` atau catatan rusak pertama,
untuk admin, supervisor, dan client-readonly. Pemeriksaan mulai dari tanda tangan terakhir sebelum rentang Anda, jadi sebulan cepat. Jika rentang terlalu besar atau
terlalu lama, jawabannya `verify_too_large`: pakai bundel dan `garda-verify`. Pemeriksaan online mempercayai server yang Anda tanyai; pemeriksaan offline tidak,
karena itu gunakan yang offline untuk hal penting. Pemeriksaan ini tidak pernah meminta signer menandatangani.

**Baca `summary.state`** (dengan `summary.tone`: `ok`, `notice`, atau `broken`). Hanya `broken` yang berarti gagal:

| `summary.state` | `valid` | nada | Arti |
|---|---|---|---|
| `valid_pinned` | `true` | ok | Benar, dan kunci yang Anda pin menjaminnya. |
| `unverified_trust` | `null` | notice | Benar, tetapi tanpa `pin`: server menjamin dirinya sendiri. |
| `unsigned_tail` | `null` | notice | Sejauh ini tidak ada yang salah; entri terbaru belum tercakup tanda tangan (juga: belum ada tanda tangan, atau yang terbaru sudah lama). Periksa lagi nanti. |
| `unverified_records` | `null` | notice | Benar; beberapa catatan berubah lagi setelah rentang dan isinya tidak bisa diperiksa. |
| `no_entries` | `null` | notice | Tidak ada entri di rentang itu. |
| `broken` | `false` | broken | Ada entri, catatan, atau tanda tangan yang tidak cocok. `first_break` menyebut yang pertama. |

`status` tetap status mentah verifier. Antarmuka menampilkan `summary.state` dan tidak pernah mewarnai selain `broken` sebagai kegagalan.
Satu pengguna hanya boleh menjalankan satu pemeriksaan sekaligus dan beberapa per menit. Pemeriksaan online memakai tanggal yang diminta apa adanya, jadi tidak menjalankan pemeriksaan rentang yang diharapkan.

## Log ekspor

Setiap bundel dan paket bukti (dibuat atas permintaan, dibaca dari salinan tersimpan, atau disimpan penjadwal) menambah satu baris ke `export_audit`
(migrasi 015, hanya tambah seperti log audit): siapa, lokasi, rentang, kapan, ukuran dalam byte, hasil (`ok`, `too_large`, `failed`),
`signing` (cara mendapat kepala rantai baru: `signed`, `reused`, `unreachable`, `refused`, `not_configured`, atau `stored`) dan keterangan singkat. Tidak ada isi catatan dan tidak pernah teks kesalahan dari signer. Permintaan yang ditolak karena pengguna sudah menjalankan ekspor atau terlalu banyak dalam semenit bukan ekspor dan tidak dicatat. Baris penjadwal bulanan (kind `scheduled`, actor `system`) hanya paket bukti akhir yang disimpan dan kegagalan; baris itu tidak ditampilkan di daftar kecuali diminta (`kind=scheduled` atau `include_system=true`; `actor` dan `kind` juga menyaring).
`GET /api/v1/sites/<lokasi>/chain/exports` menampilkan barisnya (admin dan supervisor dari realm lokasi itu; lokasi realm lain 404). Bundel tidak dikirim
bila barisnya gagal ditulis.

Setiap percobaan pengiriman email anchor harian juga satu baris (kind `anchor`, actor `system`, hasil `ok` atau `failed`), dengan
penerima, nomor entri, hash, dan nomor percobaan di keterangan. Percobaan yang gagal diulang setelah 30 detik, 2, 10, dan 30 menit,
lalu tiap jam, 24 percobaan seluruhnya (sekitar 20 jam). Seperti baris penjadwal bulanan, baris ini ditampilkan dengan `kind=anchor`
atau `include_system=true`.

## Format bundel (`garda-chain-bundle/v1`)

Zip berisi `manifest.json` (format, `site_id`, rentang, `anchor_seq`, `first_seq`, `last_seq`, kepala rantai saat ekspor, `signing` dan `signing_reason` (hasil permintaan tanda tangan baru ke signer; hanya penjelasan, putusan tetap dari tanda tangan), sha256 tiga file lain),
`entries.jsonl` (satu entri per baris: `seq`, `kind`, `record_id`, `record_hash`, `prev_hash`, `entry_hash`, `hash_version`, `origin`, `created_at`, `record_state`, dan teks `record`),
`heads.json` (tanda tangan kepala rantai, format sama dengan `signer export`) dan `keyring.json` (kunci **publik** signer). Tidak ada kunci privat di bundel.
Sebelum bundel dibuat, ekspor meminta signer (di jaringan internal server, `SIGNER_URL`) menandatangani kepala rantai saat itu; aturan penolakan signer tidak dilewati.
Bila signer tidak menjawab atau menolak, bundel tetap dibuat, berakhir di ekor tanpa tanda tangan, dan menyebut alasannya. Kepala yang ditandatangani 10 detik terakhir dipakai ulang untuk ekspor berikutnya dari lokasi yang sama.
Bila sebuah catatan di rentang diubah lagi oleh entri setelah kepala itu, bundel diteruskan sampai tanda tangan (atau ujung rantai) yang mencakup entri itu.
Rumus perhitungan ulang ada di [versi Inggris](chain-verification.md#bundle-format-garda-chain-bundlev1).

## Paket bukti bulanan (PDF)

`GET /api/v1/sites/<lokasi>/proof-pack?month=2026-11&lang=id` (admin, supervisor, client-readonly; Laporan → Paket bukti di aplikasi web)
mengembalikan PDF berisi ringkasan bulan itu, hash rantai, tanda tangan terbaru, sidik jari kunci, dan di halaman terakhir
langkah-langkah di atas. Penjadwal juga menyimpan paket bulan sebelumnya mulai hari pertama bulan. Paket ini memakai
pemeriksaan yang sama dengan `garda-verify` dan menyatakannya terus terang: **UNSIGNED TAIL** bila belum ada tanda tangan
setelah akhir bulan yang mencakup catatan terakhir, **PEMERIKSAAN RANTAI GAGAL** bila ada yang tidak cocok, **TIDAK ADA
AKTIVITAS** untuk bulan tanpa catatan. Paket yang "lolos" adalah server yang memeriksa dirinya sendiri: jalankan `garda-verify`
pada berkas ekspor dengan sidik jari yang Anda pegang. Paket untuk pengguna klien tidak memuat jumlah tanda peringatan dan
menyatakan dalam satu kalimat bila bulan itu belum final atau pemeriksaan rantai gagal. Lihat D-074, D-142.

## Peringatan: ada kunci tanda tangan baru yang belum dikenal

Setelah kunci hilang atau bocor, operator memulai epoch baru: kunci baru yang hanya dijamin oleh dirinya sendiri. **Selama
Anda belum mem-pin kunci itu, kunci lama masih berlaku**, jadi tanda tangan dari siapa pun yang memegang kunci lama tetap
lolos pada pemeriksaan Anda. Kedua pemeriksaan memberi tahu:

- `garda-verify` menulis `WARNING: untrusted new_epoch present: epoch N key <sidik jari> ...` di stderr dan di akhir
  laporannya (`key_warnings` dan `unpinned_keys` dengan `--json`). Teks peringatannya berbahasa Inggris.
- Pemeriksaan online menambahkan `summary.warning` (`unpinned_new_key`) dan `summary.warning_message`.
- Paket bukti bulanan mencetak peringatan di halaman pertama, dan web menampilkannya setelah Anda mengunduh paket. Paket
  tidak menerima pin, jadi tetap memperingatkan walaupun Anda sudah mem-pin kunci itu. Salinan yang disimpan sebelum fitur
  ini ada tidak memuat peringatan.

Peringatan ini tidak mengubah hasil maupun kode keluar, jadi jangan hanya mengandalkan kode keluar 0. **Pastikan sidik jari
baru lewat jalur terpisah** (dari vendor, bukan dari server ini atau dari berkas ekspor), lalu tambahkan sebagai `--pin`
(`pin=`) di samping pin yang sudah Anda pegang, bila ada. Bila vendor tidak memulai epoch baru, jangan di-pin: siapa pun yang bisa
menulis ke basis data dapat menambahkan kunci seperti itu. Setelah kunci bocor, tanda tangan dari kunci lama bisa diberi tanggal mundur sebelum
epoch baru dan tetap lolos selama pin lama Anda pertahankan (D-077). Paket bukti bulanan tidak menampilkan peringatan ini, dan mode
`--trust-first-use` tidak mem-pin apa pun. Lihat D-077, D-087.
