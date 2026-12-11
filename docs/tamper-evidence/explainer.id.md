# Catatan Garda: apa yang ketahuan kalau diubah, dan apa yang tidak

*English: [explainer.md](explainer.md)* · Untuk klien atau pembicaraan penjualan. Tanda seperti **[G1]** menunjuk bukti di [claims.md](claims.md).

Catatan Garda **ketahuan kalau diubah (tamper-evident), dan dijangkarkan, artinya dikunci ke pihak di luar aplikasi**. Artinya: kalau sebuah catatan diubah atau
dihapus sesudahnya, pemeriksaan yang dijalankan dengan sidik jari milik klien sendiri akan menunjukkannya, untuk catatan sebelum tanda tangan terakhir, dan pemeriksaan itu tidak bergantung pada kata-kata kami. Ini **tidak** berarti catatan
mustahil diubah.

## Apa yang dicatat Garda

Setiap absen masuk dan pulang, setiap pemindaian (scan) titik cek saat patroli, setiap insiden, dan setiap koreksi insiden sesudahnya **[G1]**.
Kode QR di titik cek punya batas waktu berlaku. Hasil scan dengan kode yang sudah lama atau salah, sinkronisasi terlambat, atau jam tablet (perangkat Satpam) yang
janggal **tetap disimpan dan diberi tanda** supaya supervisor memeriksanya; scan itu tidak dibuang. Menandai sebuah tanda sebagai "sudah
diperiksa" disimpan terpisah dan tidak menulis ke catatannya (keputusan D-070; tidak ada tes yang membaca rantai sesudah pemeriksaan) **[F1]**.

## Bagaimana catatan dirantai dan ditandatangani

1. Setiap kali catatan seperti itu disimpan, Garda menambah satu baris ke **rantai** lokasi itu, pada langkah yang sama. Baris itu berisi sidik
   jari (hash) catatan tersebut dan baris sebelumnya **[G1]**.
2. Kalau catatan atau baris diubah atau dihapus kemudian, bahkan langsung di basis data, rantai tidak lagi cocok mulai dari titik itu, dan
   pemeriksaan menyebut catatan pertama yang berubah **[G2]**.
3. Koreksi lewat aplikasi (perbaikan supervisor, absen pulang) bukan manipulasi. Koreksi menambah baris baru; baris lama tetap ada, jadi terlihat bahwa ada perubahan dan kapan. Nilai sebelumnya tidak disimpan **[G3]**.
4. Kira-kira setiap jam, dan di akhir hari setiap lokasi, **program terpisah bernama signer (penanda tangan)** menandatangani baris terbaru dengan kunci yang
   tidak bisa dipakai aplikasi. Signer berjalan sebagai proses sendiri, dengan file kunci sendiri dan akun basis data sendiri **[G4]**.
5. Signer menolak menandatangani riwayat yang lebih pendek atau berbeda. Signer juga menyimpan daftar sendiri tentang apa yang pernah ia
   tandatangani, di disknya sendiri, jadi menghapus salinan di basis data tidak membuatnya lupa **[G6]**.
6. Riwayat yang sudah ditandatangani lalu ditulis ulang dan disambung lagi supaya terlihat rapi tidak lagi cocok dengan tanda tangan, dan pemeriksaan gagal **[G5]**. Catatan sesudah tanda tangan terakhir masih bisa ditulis ulang sampai penandatanganan berikutnya (lihat kotak di bawah).

## Apa yang bisa diperiksa klien sendiri

Dengan program kecil `garda-verify`, sebuah file ekspor (`.zip`), dan **sidik jari kunci signer yang diterima saat pemasangan**, klien bisa
memeriksa di komputernya sendiri: tanpa akun, tanpa internet, tanpa sistem Garda **[G7]**. Hasilnya `VALID`, atau catatan pertama yang tidak
lagi cocok. Sidik jari yang salah akan gagal **[G7]**. Alat ini tidak menulis `VALID` biasa untuk file kosong, untuk catatan sesudah tanda tangan
terakhir, untuk catatan yang perubahannya ada di luar file, atau untuk rentang tanggal yang tidak diminta dicocokkan **[G8]**.
PDF bukti bulanan mengulang pemeriksaan ini dan mencetak langkahnya, tetapi itu server yang memeriksa dirinya sendiri. Yang menentukan adalah
pemeriksaan klien sendiri **[P1]**.

**Salinan di kotak surat Anda sendiri.** Bila dinyalakan, Garda mengirim email sekali sehari berisi sidik jari catatan bertanda tangan
terbaru tiap lokasi (termasuk absensi dan patroli Satpam). Simpan email-email itu. `garda-verify --anchor` membandingkannya dengan
ekspor di kemudian hari, sehingga rantai catatan yang dipotong, atau ditulis ulang sampai entri di email, setelah email terkirim akan
ketahuan, sekalipun ditandatangani lagi **[G9]**. Email saja tidak memeriksa catatan yang lebih lama: untuk itu ekspornya harus
mencakup hari catatan itu dimasukkan. Apa pun sesudah email yang Anda pegang tidak tercakup.

## Yang TIDAK dibuktikan

| | |
|---|---|
| **Akses administrator (root) ke server.** | Siapa pun yang punya akses root ke server tempat Garda berjalan juga bisa membaca file kunci signer dan menandatangani riwayat yang ditulis ulang. Sidik jari milik klien sendiri, ekspor lama yang disimpan klien, dan pergantian kunci yang dilakukan di depan klien membatasi hal ini **[L1]**. |
| **Catatan sesudah tanda tangan terakhir.** | Ekspor meminta tanda tangan baru dari signer saat dibuat, jadi catatan terbaru tercakup. Bila signer tidak menjawab atau menolak, file tetap dibuat, alat menampilkan `UNSIGNED TAIL` beserta alasannya dan tidak menyebutnya valid; file yang terpotong juga tampak sama **[L2]**. |
| **Ekspor lama yang dipakai seolah baru.** | File lama yang asli tetap valid selamanya untuk isinya. Lihat tanggal ekspor dan tanggal tanda tangannya **[L3]**. |
| **Angka di PDF bukti bulanan.** | Total absensi, patroli, insiden, dan tanda diambil dari basis data saat PDF dibuat. Angka itu tidak ditandatangani, dan PDF menyatakannya **[L4]**. |
| **Foto kode QR yang dicetak.** | Stiker tidak bisa berubah. Salinannya bisa dipakai ulang sampai batas waktu kode habis (30 hari secara bawaan) ditambah sekitar 24 jam **[L5]**. |
| **Satpam yang offline (tanpa jaringan) dan berbohong soal jam.** | Tablet yang offline dengan jam yang diundur bisa memakai ulang foto itu sampai batas yang sama. Tanda peringatan serta pemeriksaan GPS dan foto memberi sinyal; scan tidak diblokir (keputusan D-072) **[L6]**. |
| **Apakah isi yang dimasukkan itu benar.** | Rantai menunjukkan catatan tidak berubah sesudah disimpan, bukan bahwa catatan itu benar saat dimasukkan. Orang yang memakai aplikasinya sendiri masih bisa menambah baris baru yang salah; baris itu tampak sebagai baris baru dengan waktunya **[L7]**. |
| **Sidik jari yang Anda pegang.** | Hanya sidik jari yang diterima klien lewat jalur lain yang berlaku. Sidik jari yang tercetak di PDF adalah klaim server sendiri **[L8]**. |

Juga: catatan yang sudah ada saat rantai dinyalakan hanya terbukti sebagaimana keadaannya pada hari itu **[L9]**, dan setiap ekspor dicatat (siapa, lokasi dan rentang mana, kapan, seberapa besar), tetapi apa yang dilakukan dengan file itu sesudahnya tidak dicatat **[L10]**.

## Kata yang dipakai dan yang dihindari

Pakai: "ketahuan kalau diubah", "dikunci ke pihak di luar aplikasi", "Anda bisa memeriksanya sendiri". Hindari: "anti-manipulasi", "tidak bisa
diubah", "tidak perlu percaya kami". Lihat [claims.md](claims.md).
