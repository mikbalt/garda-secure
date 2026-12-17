# Security policy

## Reporting a vulnerability

Report it privately through a GitHub security advisory:
<https://github.com/mikbalt/garda-secure/security/advisories/new>.

Do not open a public issue, pull request or discussion about it. We acknowledge a
report within **5 business days** (WIB) and keep you updated in the advisory.

## What to include

1. The affected component (API, worker, signer, host agent, web, tablet app,
   installer, Docker Compose / nginx configuration) and the version (`/health`
   reports the backend version).
2. What an attacker can do, and which role or access they need first (none,
   tablet, `client-readonly`, `hr`, `supervisor`, `admin`, `platform-admin`).
3. Steps to reproduce on a clean install, or a proof of concept.
4. Logs or requests that show it, with secrets, tokens and personal data removed.

## Scope

In scope:

- The code in this repository: `backend/` (all four binaries), `web/`, `mobile/`,
  `infra/` and `install.sh`.
- The default configuration the installer and `infra/` produce: nginx, CSP, TLS,
  Keycloak realm files, database roles.
- Breaking tenant isolation (one client realm reading another's data), the
  hash chain or signed heads, or the guard identity on a shared tablet.

Out of scope:

- Vulnerabilities in third-party components (Keycloak, PostgreSQL, Redis, MinIO
  or Silo, nginx, Flutter, npm or Go packages) that this repo does not make worse:
  report those upstream.
- Installs that changed the default security settings, for example
  `KEYCLOAK_DEV_REDIRECTS=true` or `PREFLIGHT_ALLOW_LOCALHOST=1`, which are for
  development only.
- Physical access to an unlocked server, social engineering, and denial of service
  by traffic volume.
- Findings from automated scanners with no demonstrated impact.
