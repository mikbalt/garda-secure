---
status: Accepted
date: 2026-12-23
supersedes: [D-129]
superseded_by: []
amends: [D-130]
amended_by: []
---
# D-198 - The vendor installer as built: public DNS check, Let's Encrypt before the stack, owner account, no private CA
- **Status.** Accepted (2026-12-23, TAQ-156, folds in TAQ-136). Implements D-197 as designed.
  - Supersedes D-129: the single-slot `prev/` leaf rollback belonged to the private CA and leaves with it.
  - Amends D-130: the daily `garda-certs-renew.timer` stays; its service now runs `infra/scripts/acme.sh renew`.
- **Context.** D-197 fixed the design and its TLA+ model (`docs/models/pairing/Installer.tla`). This records the
  choices made while building it that the design left open.

## Decision

- **Steps** follow the model: host checks (exit 2 on any problem), packages, Docker, clone, `.env`, certificate,
  preflight, host agent and renewal timer, `make up`, health, owner account, summary. Each step checks the real
  artifact first.
- **`.env` is written atomically.** `gen-env.sh` writes `infra/.env.partial`, the installer adds every value
  (GHCR token, `ACME_EMAIL`, `GARDA_OWNER_EMAIL`, SMTP), then renames it. A crash leaves no half-filled `.env`
  (the model's `env` step is atomic). Values go through `awk` with `ENVIRON`, so a `|`, `&` or `\` in them is
  kept literally; `SMTP_PASSWORD` is written single-quoted, so compose does not expand a `$` in it.
- **Public DNS check.** The installer asks Cloudflare over HTTPS: `https://1.1.1.1/cdn-cgi/trace` for this server's
  public IPv4, and DoH (`https://1.1.1.1/dns-query`, JSON) for the A records of `--host`. A missing record or one
  that lacks the public IP refuses with exit 2 and prints both. Unreachable 1.1.1.1 also refuses: the check cannot
  be skipped. An IP, `localhost`, a single label and `.local`, `.lan`, `.internal`, `.localhost` names are refused
  before any lookup.
- **"The certificate is in place"** means: `cert.pem` verifies against `ACME_ROOT_PEM` (default
  `/etc/ssl/certs/ISRG_Root_X1.pem`, so issued by Let's Encrypt; Pebble's root in CI), names the host, and is valid
  for more than 30 days. Anything else, including a certificate from the old private CA, is ordered.
- **`acme.sh`** gains `check` (`certbot certonly --dry-run`, Let's Encrypt staging unless `ACME_SERVER` is set).
  `check` and `issue` use `--standalone` on the host network while nginx is not running (the installer's first run)
  and nginx's webroot while it is (a re-run that finds an expiring certificate). `renew` always passes
  `--webroot`, which overrides the standalone authenticator stored at the first issue. It installs
  `ACME_ROOT_PEM` as `ca.pem` (0644) and the chain as `cert.pem` (0644) and `key.pem` (0600).
- **Owner account** (`infra/scripts/owner-account.sh`, also usable by hand):
  - kcadm logs in as the bootstrap admin (`kc_login`) and looks the owner up by exact e-mail in the first realm of
    `KEYCLOAK_REALMS`.
  - When absent, it creates the account from JSON on stdin with a temporary credential, then grants realm role
    `admin` by id.
  - The password comes from `infra/secrets/owner-password`: the copy of `--owner-password-file` (written with
    `.env`), or 24 random bytes in URL-safe base64, drawn again until the realm's policy holds (an upper-case
    letter and a digit).
  - The grant runs on every run (a no-op when held), so a crash between create and grant heals.
  - The file is deleted once `UPDATE_PASSWORD` is gone from the account.
- **Inputs.** A supplied owner password must meet the realm policy (10+ characters, upper case, digit, not the
  e-mail). Secrets are only read from files, and a file must hold exactly one line. A secret flag such as
  `--owner-password` does not exist (unknown option, exit 2). On a re-run every first-run-only value given gets a
  warning and is ignored.
- **Health** is one 10-minute deadline (`GARDA_HEALTH_TIMEOUT`) shared by the three URLs. On time-out it prints
  the URL that did not answer and `docker compose logs --tail=30` of each unhealthy service.
- **Messages** of `install.sh` are Bahasa Indonesia (`GAGAL:`, `PERINGATAN:`, `KESALAHAN:`, `GAGAL di
  langkah: ...`). The scripts it calls (`acme.sh`, `preflight.sh`, `owner-account.sh`) keep their English
  operator messages.
- **Private CA.** `infra/scripts/certs.sh` became `dev-certs.sh` (`make dev-certs`): it refuses every name except
  `localhost`, `*.localhost`, `*.test` and `*.internal`, and has no renew or rollback. `certs-renew-if-due.sh`,
  `certs-restore-previous.sh`, their test, `make certs`, `make certs-renew` and `make certs-restore-previous` are
  gone; `docs/tls-ca.md` only points to the certificate runbook (D-125 still links to it). `ci-e2e-stack.yml` and `ci-infra.yml` use `make dev-certs`.
- **Proof.** `infra/scripts/test-install.sh` (stubbed host; docker plays certbot and kcadm, signing with a test
  root through `ACME_ROOT_PEM`) covers the new inputs, the DNS refusals, the dry run before the order before
  `make up`, the Let's Encrypt failure and resume, no re-order of a valid certificate, the re-order of an expiring
  or foreign one, the owner created once and its password file kept and then deleted, and exit codes.
  `ci-installer.yml` runs the real install on a bare `ubuntu-24.04` runner:
  - the runner's public name is `<ip-with-dashes>.sslip.io`, so the DNS check is real;
  - Pebble v2.10.3 (release binaries, checksums pinned, since Docker is not installed yet) validates HTTP-01 on
    port 80 against certbot `--standalone`;
  - it checks the owner is realm `admin` and not `platform-admin`, and greps the install log and
    `docker compose logs` for the password;
  - it re-runs with the account's `UPDATE_PASSWORD` cleared (nothing changes, no order, the file is deleted),
    restarts the Docker daemon and waits for health, and checks the refusals (IP, DNS mismatch, lost `.env`,
    subnet, port) exit 2.

## Rejected

- Asking a resolver on the host (`getent`, `dig`): it may answer from `/etc/hosts` or a split-horizon LAN DNS,
  which is not what Let's Encrypt sees, and `dig` is not on a bare image.
- Comparing the A record with the interface addresses: cloud VPSs often have the public IP only on the provider's
  NAT.
- Recognising Let's Encrypt by the issuer name: it cannot be tested against Pebble and says nothing about the
  chain. Verifying against the root does both.

## Left out

- The tablet's bundled CA (`mobile/assets/certs/`, `TrustStore`, the optional CI step in `ci-mobile.yml` and the
  `private_ca` telemetry field across backend, app and web) is the tablet's part of the design (D-195, TAQ-157).
  It is harmless meanwhile: without the file the app trusts the system CAs, which include ISRG Root X1.
