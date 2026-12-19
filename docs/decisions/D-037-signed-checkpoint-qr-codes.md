---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-037 — Signed checkpoint QR codes
- **Date:** 2026-10-12 · **Status:** Accepted
- `SP1:<checkpoint_id>:<sig>` (HMAC, version stored in the checkpoint JSON).
  Tablets never receive payloads. Custom codes remain legacy (`qr_unsigned`);
  bad/outdated signatures are accepted but flagged `qr_invalid`.
  `POST /patrol/routes/:id/regenerate-qr` = reprint; rotating
  `QR_SIGNING_SECRET` invalidates every printed code.
