---
status: Superseded
date: 2026-12-11
supersedes: []
superseded_by: [D-197]
amends: []
amended_by: []
---
# D-125 - Public cert path: private CA only, no public/ACME cert in the shipped product ([TAQ-67](https://linear.app/taqyudin/issue/TAQ-67))
- Status: accepted 2026-12-11.

GARDA installs ship a **private CA** (`infra/scripts/certs.sh` → `ca.pem`, 10 years, name-constrained to `SERVER_HOST` + `localhost`). The server certificate is signed by that CA; every tablet and operator PC trusts the one `ca.pem`. We do **not** ship a public/ACME certificate in the default install because most real deployments run on a LAN hostname or IP where public CAs cannot issue, and because the private CA keeps the whole chain under the customer's control (self-hosted; no SSH-in, see D-127).

- **Doc.** [docs/tls-ca.md](../tls-ca.md): how to generate `ca.crt` with `infra/scripts/certs.sh`, install it on Windows (`certmgr` → Trusted Root), macOS (Keychain → System → Always Trust) and Linux (`/usr/local/share/ca-certificates/` + `update-ca-certificates`), and verify the chain with `openssl s_client` or `curl --cacert`. README now links to it from the TLS section.
- **ACME path kept.** A customer who runs on a public hostname can still swap in a Let's Encrypt cert; the procedure is in `docs/ops/certificates.md` (`scripts/acme.sh`, D-067). This decision is about the default install, not a prohibition.
- **Related.** D-067 (ACME tooling on Pebble), D-053 (brand rename kept `securepatrol-ca.crt` filename), D-127 (support scope excludes operator-side deployment, including CA install on PCs).
