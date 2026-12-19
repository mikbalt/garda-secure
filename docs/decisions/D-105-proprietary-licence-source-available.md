---
status: Accepted
date: 2026-12-08
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-105 - Proprietary licence, source-available
- **Date:** 2026-12-08 · **Status:** Accepted (owner); the wording is a draft for a lawyer to check
- The repository is public but not open source: [LICENSE](../../LICENSE) reserves all rights (English governs, Indonesian
  translation, law of the Republic of Indonesia). Using, deploying or copying needs prior written permission.
- `web/package.json` says `"license": "UNLICENSED"` and stays `private`; `mobile/pubspec.yaml` stays `publish_to: 'none'`.
- Third-party components keep their own licences and notices. A new dependency under GPL or AGPL must not be linked into
  the API/signer/verifier binaries, the web bundle or the tablet app.
- `install.sh` is unchanged: it checks no licence, permission is a matter of agreement.
