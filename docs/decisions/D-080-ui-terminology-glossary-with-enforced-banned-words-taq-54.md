---
status: Accepted
date: 2026-12-02
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-080 - UI terminology glossary with enforced banned words (TAQ-54)
- **Date:** 2026-12-02 · **Status:** Accepted.
- `docs/glossary.md` fixes one word per thing (Satpam, Lokasi vs Posisi GPS, Tablet vs Perangkat, kesalahan, Kirim/Perbarui, menit, email; no Silakan, no exclamation marks). A vitest over `web/src/i18n/*.id.ts|*.en.ts` and a Dart test over `mobile/lib/l10n/*.dart` fail on the banned words.
- Existing violations (199 web, 18 mobile) are in a shrinking allowlist in each test so CI stays green; new ones fail, and so does an allowlist entry that is already fixed. TAQ-55 fixes the copy and removes the allowlists. Keys are never renamed. (D-079 was left free for PR #87.)
