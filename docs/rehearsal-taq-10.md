# Let's Encrypt tooling on Pebble (2026-11-23, TAQ-10)

Record moved from the runbook (TAQ-117). Procedure: [Public certificate (Let's Encrypt)](ops/certificates.md#public-certificate-lets-encrypt--production-tls).

**Verified how (2026-11-23, TAQ-10).** `scripts/acme.sh` was run against a local
[Pebble](https://github.com/letsencrypt/pebble) ACME test server on a scratch Docker network with
the real nginx TLS snippet and the same webroot mount: issue (HTTP-01 through nginx on port 80), chain verified
against the root, nginx reloaded, forced renewal replaced the served certificate (serial changed,
no downtime), `renew` without `-f` left a not-yet-due certificate alone, a certificate with < 7
days left was refused. **Not done here (needs a real public hostname and port 80 from the
internet):** one issue against Let's Encrypt itself (staging, then production). Do that
on the production server after DNS is in place and record the date here.
