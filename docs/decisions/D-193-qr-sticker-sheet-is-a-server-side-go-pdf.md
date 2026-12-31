---
status: Accepted
date: 2026-12-23
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-193 - The QR sticker sheet is a server-side Go PDF (fpdf + boombuler/barcode)
- **Status.** accepted (2026-12-23, TAQ-160, folds TAQ-150).
- **Context.** The owner prints checkpoint QR codes, cuts them and sticks them on site. The only print path was
  the browser print of one route at a time (Patroli > Rute > Cetak kode QR), and nothing on it said the code
  expires: a signed code is valid for `QR_WINDOW` (30 days, D-072), after which every scan is flagged
  `qr_stale` (TAQ-150).
- **Decision.**
  - New `GET /sites/:id/qr-stickers` (admin, supervisor; `h.siteFor` checks the caller's realm owns the site)
    returns one A4 PDF for the whole site: every checkpoint of its **active** routes, one block per route,
    3 x 4 stickers of 62 x 65 mm (cut lines dashed). Each sticker has a small GARDA wordmark, the checkpoint
    name, a 34 mm QR code, "Berlaku sampai <date>" and "site - route" in small type.
  - The QR is 34 mm for a version-6 SP2 payload (85 characters, ECC M): about 0.8 mm per module, with at least
    4 modules of white around it. The decoder check read every code of a 100 dpi render.
  - The expiry is read back from each freshly issued payload (`fieldauth.ParseWindowedQR`), so the printed date
    is exactly the window the server will verify; it is shown in the site's time zone with
    `notification.FormatDate`. A legacy unsigned code prints a red "Kode lama: buat ulang kode QR rute" line.
  - Generated in Go with the PDF library already used for reports and the proof pack (`go-pdf/fpdf`, DejaVu
    fonts from `internal/export`). The QR modules are drawn as vector rectangles from
    `github.com/boombuler/barcode/qr`, a small pure-Go encoder that was already in the module graph through
    fpdf; it is now a direct dependency. No headless browser.
  - The existing per-route print sheet also shows "Berlaku sampai <date>" under each code (read from the SP2
    payload in the browser), so neither print path hides the expiry.
  - Web: "Cetak stiker QR" on each active site card in Pengaturan > Lokasi & Perangkat > Lokasi (`/settings/locations/sites`, capability `printQrStickers`, admin
    and supervisor). An empty site answers 404 `no_active_checkpoints`, shown as a toast.
- **Rejected.** Server-side HTML to PDF (needs Chromium on the server). Browser-only rendering with the web's
  `qrcode` package (no PDF library in the web app, and it would bypass a backend authorization test). A client
  user gets no sticker sheet: printing issues new valid codes.
- **Known limits.** The logo is a placeholder wordmark box (TODO(TAQ-50)). Sticker copy is Indonesian; the date
  follows the site's notification language. A route that continues on a new page has no repeated heading; each
  sticker's footer names its route.
