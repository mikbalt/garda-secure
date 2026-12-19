---
status: Accepted
date: 2026-12-02
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-082 - Copy fixes of the UI text review (TAQ-55)
- **Date:** 2026-12-02 · **Status:** Accepted. Applies D-080.
- Indonesian text says "Satpam" for guard everywhere (web dictionaries, error codes, tablet strings); "NIK/ID" became "ID karyawan" (NIK is a national ID number); no "Terima kasih!" or "Semua siap!"; "Panduan setup" is "Panduan pengaturan"; "Swafoto" is "foto selfie"; the tablet sign-out is "Keluar"; upload wording is "mengirim data", download is "diperbarui".
- Plain language first: `kc_unavailable`, the SMTP/DNS errors and `login.notDevice` say what to do first and put the technical cause after "Detail teknis:" in the same string (a collapsible UI element was not built). The tablet completion text is "Patroli selesai. {n} dari {m} titik terverifikasi." Keys and ids are unchanged. The allowlists of the glossary tests are now empty and no tablet string is longer than 140 characters.
