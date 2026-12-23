# Cetak stiker QR titik patroli

Satu file PDF berisi stiker QR untuk semua titik patroli di satu lokasi. Gunting, lalu tempel di tiap titik.

## Cara mencetak

1. Buka **Pengaturan > Lokasi & Perangkat > Lokasi**.
2. Di kartu lokasi yang mau dicetak, klik **Cetak stiker QR**.
3. File `stiker-qr-....pdf` terunduh. Buka, lalu cetak di kertas **A4** dengan ukuran **100% / ukuran asli**
   (jangan pilih "sesuaikan dengan halaman", supaya QR tidak mengecil).
4. Gunting di garis putus-putus dan tempel tiap stiker di titiknya, setinggi mata. Laminasi stiker yang
   dipasang di luar ruangan.

Tombol ini hanya ada untuk Administrator dan Supervisor. Kalau muncul pesan *"Lokasi ini belum punya titik
patroli di rute aktif"*, buat rute patroli dulu di menu **Patroli > Rute**.

## Isi PDF

![Contoh lembar stiker QR](img/cetak-qr-contoh.png)

- Satu halaman A4 memuat sampai 12 stiker (3 kolom x 4 baris). Tiap stiker kira-kira 6 x 6,5 cm.
- Stiker dikelompokkan per **rute patroli**. Hanya rute yang **aktif** yang dicetak.
- Tiap stiker berisi: logo GARDA, nama titik, kode QR, tanggal **Berlaku sampai**, dan nama lokasi serta rute
  di bagian bawah.

## Tanggal "Berlaku sampai"

Kode QR berlaku **30 hari** sejak dicetak. Tanggal habisnya tercetak di tiap stiker.

- **Cetak ulang dan ganti semua stiker sebelum tanggal itu.** Setelah tanggal habis, scan satpam tetap
  tersimpan, tapi ditandai *QR kedaluwarsa* dan muncul di **Sinyal kecurangan**.
- Setiap kali dicetak, kode yang baru berlaku 30 hari lagi dari hari itu. Stiker lama tetap bisa dipakai
  sampai tanggalnya sendiri habis.
- Kalau ada stiker bertulisan merah **"Kode lama: buat ulang kode QR rute"**, buka **Patroli > Rute**, pilih
  rute itu, klik **Buat ulang kode QR**, lalu cetak ulang stiker lokasi ini.
