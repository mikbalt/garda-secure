# Panduan perawatan GARDA

Untuk pemilik proyek. Isinya: apa yang perlu dicek rutin, cara menangani Pull
Request (PR) otomatis dari Dependabot, dan cara melanjutkan pekerjaan bersama
Claude atau developer lain. Detail teknis server ada di [runbook](ops/README.md).

## Peta repo dalam 1 menit

| Mau tahu | Buka |
|---|---|
| Apa yang sudah selesai, apa yang tersisa | [PROGRESS.md](../PROGRESS.md) = klaim + log *Done*; pekerjaan berikutnya ada di Linear (tim TAQ) |
| Kenapa sesuatu dibuat begitu | [docs/decisions/](decisions/README.md) — setiap keputusan bernomor D-xxx |
| Aturan kerja untuk agent/developer | [CLAUDE.md](../CLAUDE.md) |
| Fitur dan kebutuhan produk | [PRD](../SecurePatrol%20PRD-v3.md) |
| Menjalankan dan merawat server | [ops/README.md](ops/README.md) |
| Panduan sales (PDF/HTML) | [sales-guide/](sales-guide/) |

Branch utama: **`init`**. Semua pekerjaan berakhir di sana.

## Rutin bulanan (± 15 menit)

1. **GitHub → tab *Actions*.** Pastikan workflow terakhir di `init` hijau (✓).
   Kalau merah (✗), minta Claude: *"cek kenapa CI merah di init dan perbaiki"*.
2. **GitHub → tab *Pull requests*.** Dependabot membuka paling banyak satu PR per
   bagian (backend, web, mobile, actions, docker) setiap awal bulan, isinya hanya
   update kecil (minor/patch). Lihat aturan di bawah.
3. **Server** (kalau sudah produksi): cek e-mail alert dari Alertmanager, status
   backup di *Pengaturan → Cadangan data*, dan sisa disk (docs/ops/monitoring.md).

## Menangani PR Dependabot

Dependabot adalah bot GitHub yang mengusulkan versi baru library. Aturannya:

| Kondisi PR | Tindakan |
|---|---|
| Judulnya "Bump the … group" (update kecil) **dan** semua centang hijau ✓ | Klik **Merge pull request** → **Confirm**. Selesai. |
| Ada centang merah ✗ | Jangan di-merge. Tulis komentar `@dependabot close`, atau minta Claude memperbaikinya. |
| Ragu / tidak paham isinya | Minta Claude: *"tinjau PR Dependabot yang terbuka, merge yang aman, tutup sisanya"*. |

Update **besar** (major) sengaja tidak diusulkan Dependabot karena sering merusak
build. Itu dikerjakan terencana (lihat daftar di bawah). Keycloak juga tidak
pernah lewat Dependabot: setiap update Keycloak memigrasi database login dan harus
mengikuti docs/ops/keycloak.md.

## Upgrade besar yang sudah direncanakan

Kerjakan satu per satu, masing-masing di sesi tersendiri bersama Claude, dan
selalu sebelum tanggal *end of life*-nya:

| Komponen | Sekarang | Target | Catatan |
|---|---|---|---|
| Node (build web) | 24 LTS | LTS berikutnya | Node 24 habis dukungan April 2028. Samakan `ci-web.yml`, `web/Dockerfile`, dan `@types/node` (D-091) |
| React | 19 | major berikutnya | `overrides` di `web/package.json` menyamakan `react-is` milik recharts dengan React (D-093) |
| Recharts (grafik beranda) | 3.11 | major berikutnya | `ResponsiveContainer` v3 mengukur lewat `clientWidth/clientHeight` + `ResizeObserver`, fake di `WeeklyChart.test.tsx` mengikuti bentuk itu |
| Vite | 8 | major berikutnya | CI memeriksa hasil build dengan `web/scripts/check-build.mjs`; browser minimum diatur di `build.target` (D-095) |
| Zod / Tailwind | — / 4 | — / major berikutnya | Tailwind 4.3.5 via `@tailwindcss/vite`, CSS entry pakai `@import 'tailwindcss'` + `@config` (D-132). Zod tidak dipakai di repo ini |
| Flutter (tablet) | 3.50 | rilis stabil berikutnya, ±2× setahun | Samakan `FLUTTER_VERSION` di `ci-mobile.yml` dengan versi di laptop developer (`flutter --version`) |
| Push tablet (FCM) | registration token | Firebase Installation ID (`register()`) | API lama ditandai usang di firebase_messaging 17; ubah backend + aplikasi bersamaan (D-058) |
| Redis | 8 | major berikutnya | Image `redis:8.6.10-alpine`; klien Go `go-redis/v9` v9.24.1 mendukung Redis 8 penuh (RESP2 default, no code change). Perintah yang dipakai (PING, BRPOP, SETNX, Pipeline) tidak berubah |
| Grafana | 13.4 | major berikutnya | Image `grafana/grafana:13.4.0`. Panel dashboard di `infra/grafana/dashboards/*.json` hanya pakai `timeseries`, `stat`, `row` (bukan Angular `graph/singlestat/worldmap`), jadi tidak terkena pencabutan plugin Angular di v13. Datasource provisioning (`prometheus` + `alertmanager` dengan `implementation: prometheus`) tidak berubah |
| Go | 1.26 | rilis berikutnya saat 1.26 habis dukungan | Kebijakan D-031 |
| Keycloak | 26.8 | patch 26.x berikutnya | Hanya lewat docs/ops/keycloak.md (backup → deploy → `make keycloak-smoke`) |

## Melanjutkan pekerjaan dengan Claude

Mulai sesi baru di folder repo, lalu tulis misalnya:

- *"Baca CLAUDE.md, PROGRESS.md, dan docs/decisions/README.md, lalu lanjutkan issue Linear (tim TAQ) yang paling penting."*
- *"Kerjakan TAQ-…"* (ID issue dari Linear)
- *"Upgrade React ke 19 sesuai docs/maintenance.md."*

Claude mengikuti protokol di CLAUDE.md: klaim tugas di PROGRESS.md, uji, catat
keputusan, lalu push ke `init`.

## Kalau ada yang macet di PC developer

| Gejala | Penyebab biasa | Solusi |
|---|---|---|
| `npm ci` gagal *EPERM … esbuild.exe* | Masih ada `vite`/`npm run dev`/preview yang berjalan dan mengunci file | Tutup terminal yang menjalankannya (atau Task Manager → `node.exe`), lalu `cd web && npm ci` |
| Web di browser tidak bisa sampai ke beranda | Sisa login lama di browser | Buka `https://<server>/?reset` (docs/ops/troubleshooting.md) |
| Banyak folder di `.claude/worktrees/` | Sisa kerja agent paralel | Aman dihapus jika branch-nya sudah di-merge: `git worktree prune` |
