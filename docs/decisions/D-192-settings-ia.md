---
status: Accepted
date: 2026-12-23
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-192 - Settings has four buckets with pages inside
- **Status.** accepted (2026-12-23).
- **Context.** TAQ-161. Pengaturan had 11 flat sections in three groups ("Lokasi & perangkat", "Notifikasi",
  "Seluruh instalasi"), each a `?tab=` value on `/settings`. A platform-admin saw five install-wide entries, a
  realm admin six. The owner is not technical; 11 entries is too many to scan. PR #284 (TAQ-144, TAQ-149) already
  deleted the payroll settings tab, its template editor and their tests, so no payroll page is left to remove here.
- **Decision.** Settings has four buckets. Each is one left-nav item (a pill on small screens); a bucket with more than
  one page shows its pages as tabs. URLs are `/settings/<bucket>/<page>`. Who sees a page is unchanged (realm admin,
  platform-admin, realm admin without platform rights); a bucket with no visible page is hidden. The ticket's
  "Petugas & Perangkat" bucket is not made: guards, routes and QR stickers live on their own pages outside settings,
  and moving them is not IA. Operator alerts sit under Sistem, not Peringatan: they are about the install, not about
  guards' work. Bare `/settings` opens the first visible page (realm admin: Lokasi; platform-admin: Kanal pengiriman,
  as before). A realm admin who opens an install-wide page gets the "Pengaturan seluruh instalasi" explanation, as
  before. Page descriptions in the old nav are dropped; each page already shows its own in its header. The push link
  for device events becomes `/settings/locations/devices`.

  | Old URL | Old label (group) | New URL | Bucket |
  |---|---|---|---|
  | `/settings?tab=sites` | Lokasi (Lokasi & perangkat) | `/settings/locations/sites` | Lokasi & Perangkat |
  | `/settings?tab=devices` | Tablet (Lokasi & perangkat) | `/settings/locations/devices` | Lokasi & Perangkat |
  | `/settings?tab=rules` | Aturan peringatan (Notifikasi) | `/settings/alerts/rules` | Peringatan |
  | `/settings?tab=log` | Riwayat notifikasi (Notifikasi) | `/settings/alerts/log` | Peringatan |
  | `/settings?tab=channels` | Kanal pengiriman (Seluruh instalasi) | `/settings/alerts/channels` | Peringatan |
  | `/settings?tab=clients` | Perusahaan klien (Lokasi & perangkat) | `/settings/company/clients` | Perusahaan |
  | `/settings?tab=system` | Status sistem (Seluruh instalasi) | `/settings/system/status` | Sistem |
  | `/settings?tab=backups` | Cadangan data (Seluruh instalasi) | `/settings/system/backups` | Sistem |
  | `/settings?tab=ops` | Alert operasional (Seluruh instalasi) | `/settings/system/ops` | Sistem |
  | `/settings?tab=opslog` | Log alert operasional (Seluruh instalasi) | `/settings/system/opslog` | Sistem |
  | `/settings?tab=platform` | Pengaturan seluruh instalasi (Seluruh instalasi) | `/settings/system/platform` | Sistem |

- **Consequences.** Old `/settings?tab=` links (bookmarks, push notifications already delivered, the sales guide)
  redirect to the new URL with their other parameters (`new=1`) kept; an unknown tab (for example `payroll`) opens
  bare `/settings`. The redirect map (`web/src/pages/settings/ia.ts`) ships in the release after
  quick-fix-2026-12-22 and is removed in the release after that one. Screenshots that show the old 11-entry nav
  are stale until regenerated.
