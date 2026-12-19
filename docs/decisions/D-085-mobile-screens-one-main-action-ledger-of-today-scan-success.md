---
status: Accepted
date: 2026-12-02
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-085 - Mobile screens: one main action, ledger of today, scan success with evidence line (TAQ-53)
- **Home.** One large ink button ("Mulai patroli", or "Lanjutkan patroli" with the route name while one runs), then the next due patrol, the shift card, a ledger of today's checkpoint entries (mono time, checkpoint, QR or manual icon; read from the running patrol on the tablet, so it works offline) and the three report actions as plain rows. The SOS alert card is one compact row, with "+n" for more alerts.
- **Scan success.** After a scan or a manual check-in a non-modal bottom sheet (closes itself after 6 s or with Lanjut; SOS and the finish prompt stay reachable) shows `ScanSuccessPanel`: a check that draws once in 200 ms, the checkpoint name, then one mono line `HH:mm:ss · lat, lng · Kode lokal xxxxxxxx` ("Local ref" in English). With system reduced motion the finished check shows at once. The scanner still only returns the checkpoint (plus the GPS fix and scanned text it already had); scanning, matching and the signed QR window (D-072) are unchanged.
- **The short code is local.** `scanRef` is the first 8 hex of SHA-256 over the scanned text and the scan time, computed on the tablet. It lets a guard tell scans apart; it is not the server's chain hash (D-078 has no per-record hash in the API). Manual check-ins show "GPS belum ada" and "Dicatat manual", no code.
- **Lock screen.** Message colours come from tokens (`danger`, `warn`, `sosFg`); a supervisor is marked by an icon and the word, not by colour; `pin_screen_test.dart` checks 4.5:1 in both themes. The due-patrol card re-evaluates overdue every 30 s.
- **Dark mode.** The patrol, manual check-in and PIN screens now read `context.buku` instead of the light-only `AppColors`; the PIN screen is plain paper (no navy backdrop). Segment and marker colours come from `statusColor(BukuColors, status)`. Setup and a few report screens still use `AppColors` (follow-up).
