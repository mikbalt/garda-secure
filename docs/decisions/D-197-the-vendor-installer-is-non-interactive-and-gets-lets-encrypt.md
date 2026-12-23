---
status: Accepted
date: 2026-12-23
supersedes: [D-125]
superseded_by: []
amends: [D-067, D-096]
amended_by: []
---
# D-197 - The vendor installer: non-interactive, seeds the owner account, requires a public DNS name and Let's Encrypt
- **Status.** Accepted (2026-12-23, TAQ-156, folds in TAQ-136; owner answers relayed by the CEO the same day).
  - Supersedes D-125: the product no longer ships a private CA.
  - Amends D-096 (the installer) and D-067: the ACME certificate is now the only certificate, not one kept next to the
    private CA.
- **Context.** In V1 a vendor engineer installs GARDA on the customer's VPS; the owner never runs the installer.
  `install.sh` (D-096) already does host checks, Docker, the clone, `.env`, preflight, `make up` and health checks,
  and it is idempotent. TAQ-156 needs four things it lacks:
  - the first owner account;
  - a public certificate;
  - every value settable from a flag or the environment;
  - clear exit codes.

  The owner decided that every install has a public DNS name and a Let's Encrypt certificate. That gives one tablet
  APK for every customer (D-195), and the phone PWA (D-196) works everywhere.

## Decision

- **Language: stay POSIX `sh`.** `install.sh` already exists, is tested by `infra/scripts/test-install.sh` and the
  "One-command install on Ubuntu 24.04" CI job, and runs as `curl | sudo sh`. A Go CLI would need a release binary
  for each architecture before Docker is even installed, and would rewrite 600 tested lines for no new capability.
- **Every value comes from a flag or a `GARDA_*` environment variable.** No prompt is needed when the values are
  given; an interactive run may still prompt for a missing value on `/dev/tty`, as `--ghcr-token` does today. New
  flags:

  | Flag | Environment | Default |
  |---|---|---|
  | `--host` (now must be a public DNS name) | `GARDA_HOST` | required on the first run; an IP or a `.local`/`.lan`/`.internal` name is refused (exit 2) |
  | `--acme-email` | `GARDA_ACME_EMAIL` | the owner e-mail |
  | `--owner-email` | `GARDA_OWNER_EMAIL` | required on the first run |
  | `--owner-name` | `GARDA_OWNER_NAME` | "Pemilik" |
  | `--owner-password-file` | `GARDA_OWNER_PASSWORD_FILE` | generated |
  | `--smtp-host`, `--smtp-port`, `--smtp-user`, `--smtp-from`, `--smtp-password-file` | `GARDA_SMTP_*` | empty (no e-mail) |
  | `--ghcr-token-file` (next to `--ghcr-token`) | `GARDA_GHCR_TOKEN_FILE` | as D-117 |

  Secrets come only from files, never as a flag value, because the process list and the shell history keep flag
  values. `sudo` drops the environment, so the runbook writes `curl ... | sudo GARDA_HOST=... sh -s -- ...`. A
  first-run-only value given again on a re-run gets a warning and is ignored, as today.
- **DNS check first.** Before anything else, the host checks resolve `--host` through public DNS and compare the
  result with the server's public IP. A mismatch is exit 2 with both addresses printed. Port 80 must be free.
- **Let's Encrypt before the stack starts; no private CA, no self-signed certificate.**
  - The installer no longer runs `make certs`. Right after `.env`, while nothing listens on port 80, it gets the
    certificate with certbot in `--standalone` mode: first a staging dry run (`certbot certonly --dry-run`, a new
    `acme.sh check` mode), then the production order (`acme.sh issue`, D-067).
  - The dry run keeps failed attempts off the production rate limit (5 failed validations per hour per host).
  - The certificate is installed as `nginx/certs/cert.pem` + `key.pem`, and `ca.pem` is set to the system's ISRG
    Root X1 (`ACME_ROOT_PEM`) so the monitoring probes keep verifying. nginx therefore only ever serves the Let's
    Encrypt certificate.
  - `infra/scripts/certs.sh` and the tablet's bundled CA leave the product. The private CA stays only as a dev and
    test fixture (local `make up` on `localhost`, and CI's ACME test server, Pebble, through `ACME_SERVER` /
    `ACME_CA_BUNDLE`, which are test hooks like `GARDA_OS_RELEASE`).
- **A Let's Encrypt failure stops the install.** Nothing needs rolling back: the stack has not started and only
  `.env` exists. The installer exits 1, prints what to check (where the A record points compared with this server's
  public IP; port 80 reachable from outside) and "run the same command again". The re-run keeps `.env` and retries
  the order.
- **Owner account: realm `admin` only; the password never appears in logs.**
  - The owner gets realm role `admin` in the first realm of `KEYCLOAK_REALMS`. In V1 the vendor keeps
    platform-admin, and the owner has no platform-admin seat: system update, backups and ops alerts stay with the
    vendor's operator account.
  - The password is generated as 24 random bytes (URL-safe base64) and written to `infra/secrets/owner-password`
    (mode 0600, root) **before** the account is created, so a crash between the two reuses the same password.
  - The account is created with `kcadm.sh create users -r <realm> -f -`, the JSON (with the credential,
    `temporary: true`) on **stdin**, never in argv. OTP enrolment is already forced at first sign-in (D-034).
  - The summary prints the password only when stdout is a terminal; otherwise it prints the file path.
  - At handover the owner sets their own password (the generated one is temporary). A re-run deletes the file once
    the account no longer has the `UPDATE_PASSWORD` required action. A re-run finds the account by e-mail and never
    resets it.
  - The CI install job greps the whole install log and `docker compose logs` for the password, and fails if it is there.
- **State: `infra/.env` and the artifacts themselves; there is no installer state file.**
  - `.env` (0600) stays the one config file for compose, and now also records `ACME_EMAIL` and `GARDA_OWNER_EMAIL`.
  - Each step checks the real thing before acting: `.env` exists; `cert.pem` exists, its issuer is Let's Encrypt,
    its SAN is the host and it is valid for more than 30 days; the stack answers health; the owner account exists.
  - A state file could disagree with the machine; the machine cannot.
- **Reboot: nothing new.** Docker is enabled at boot and every service has `restart: always`; the host agent and the
  renewal timer are already systemd units. There is no `garda.service` for compose, because two supervisors
  (systemd and Docker's restart policy) would fight. CI proves it by restarting the Docker daemon and waiting for
  health again.
- **Health gate: no retry prompt.** The installer waits within a bound (10 minutes in total on the first run,
  because Keycloak's first start is slow), then fails with the URL that did not answer, `docker compose ps` of the
  unhealthy services and their last 30 log lines. It exits 1; the re-run is the retry and resumes.
- **Renewal.** The existing daily `garda-certs-renew.timer` now runs `acme.sh renew` through nginx's webroot (D-067).
  It does nothing until 30 days before expiry. The private-CA leaf renewal leaves the product along with the
  private CA.
- **Exit codes.** 0 installed; 1 failed, and a re-run resumes; 2 refused (usage, host checks, DNS mismatch).
- **Summary.** It prints the URL, the owner e-mail and password (or its file path), and "next: sign in as the
  owner, then Pengaturan terpandu". It no longer names the KC bootstrap admin as the way to create users.

## Phases (checked with TLC)

Spec: [Installer.tla](../models/pairing/Installer.tla). It models a crash at any step, a Let's Encrypt failure, a
health time-out, and up to three runs. TLC: 75 states, and all rules hold:
- secrets are generated once;
- the owner account is created once;
- nginx only ever serves the Let's Encrypt certificate;
- there is no new production order once a certificate is in place;
- exit 0 means healthy, the account exists and the certificate is from Let's Encrypt.

The chart hides only the end state.

```mermaid
stateDiagram-v2
  state "Running" as s0 {
    s1: Writing .env
    s2: Getting the Let's Encrypt cert
    s3: Starting the stack
    s4: Waiting for health
    s5: Creating the owner account
    s6: Finishing
  }
  state "Stopped" as s7 {
    s8: Stopped before the certificate
    s9: Stopped early
    s10: Stopped early, installed before
    s11: Installed
  }
  [*] --> s1
  s1 --> s8: the run is cut off
  s1 --> s2: creates .env or keeps the existing .env
  s2 --> s8: Let's Encrypt fails [DNS or port 80] or the run is cut off
  s2 --> s3: Let's Encrypt issues the cert or the cert is already there
  s3 --> s9: the run is cut off
  s3 --> s4: next step
  s4 --> s9: the run is cut off or health checks time out
  s4 --> s5: health checks pass
  s5 --> s9: the run is cut off
  s5 --> s6: creates the owner account or account exists, keeps it
  s6 --> s11: prints the summary
  s0 --> s10: the run is cut off
  s7 --> s1: the vendor runs install.sh again
```

The model leaves out host checks, packages, Docker and the clone (unchanged from D-096, plus the new DNS check), and
the database dump before an update.

## Trust boundary

The installer runs as root on the customer's VPS, with secrets supplied by the vendor engineer. Secrets enter only
through files or a TTY, are written to `infra/.env` or `infra/secrets/` (mode 0600), and leave only through the
summary on a terminal. Let's Encrypt sees the host name and the ACME e-mail. The owner account gets realm `admin`;
platform-admin stays with the vendor in V1.

## Risks

- **DNS not ready at install time** is the most likely failure. The runbook makes "the A record points here" step 1,
  and the DNS check refuses the install before anything is written.
- **Port 80 must stay open** for renewal; the installer does not change the firewall (D-096). If the renewal timer
  fails, the existing `CertificateExpiresSoon` alert fires.
- **Tablets built before this change** bundle the private CA. They keep working, because the tablet also trusts the
  system CAs, but they are rebuilt with the next release.
