# Certificates (INF-D3, INF-N5, D-197)

Every GARDA server has a **public DNS name** and one **Let's Encrypt** certificate
([D-197](../decisions/D-197-the-vendor-installer-is-non-interactive-and-gets-lets-encrypt.md),
which superseded the private CA of D-125). Browsers, the tablet APK and the guard phone
trust it through the system store: nothing is installed on any device. nginx serves the
same `nginx/certs/cert.pem` + `key.pem` on 443 and 9443 (photo links), so one certificate
covers both. Let's Encrypt does not issue for IP addresses, `localhost` or LAN names.

`make dev-certs` (a dev CA for `localhost`, `*.test` and `*.internal`) exists only for
developer PCs and CI. It refuses any other name.

## Public certificate (Let's Encrypt) — production TLS

**First certificate.** [`install.sh`](../../install.sh) gets it ([Install](install.md)):
after it writes `infra/.env` and before the stack starts, while nothing listens on port
80, it runs

```bash
sh infra/scripts/acme.sh check   # certbot --dry-run against Let's Encrypt staging
sh infra/scripts/acme.sh issue   # the production order
```

with certbot answering the HTTP-01 challenge itself on port 80 (`--standalone`). The dry
run keeps a broken setup off the production rate limit (5 failed validations per hour per
host). A failure stops the install with exit 1 and says what to check: the `A` record of
the host points at this server's public IP, and port 80 is reachable from the internet.
The same command run again keeps `.env` and orders again. A re-run skips the order while
`cert.pem` chains to ISRG Root X1, names the host and is valid for more than 30 days.

`scripts/acme.sh` runs certbot in a container, checks the result with the same rules as
`make preflight` (name, key, chain, ≥ 7 days left) **before** it replaces anything,
installs `cert.pem`/`key.pem` (key stays `0600`) and `ca.pem` = ISRG Root X1 (the system
copy, `ACME_ROOT_PEM`; the monitoring probes verify against it). While nginx runs it uses
nginx's webroot (`/.well-known/acme-challenge/` from `infra/acme/webroot`) and does
`nginx -t && nginx -s reload` (no downtime). If any check fails the previous certificate
stays in place.

Prerequisites that cannot be scripted: the DNS `A` record points at the server (the
installer refuses to start otherwise, with both addresses printed); port 80 (and
443/9443) are open in the firewall/NAT from the internet, also later, for renewals.

**Renewal.** The systemd timer `garda-certs-renew.timer` (installed by `install.sh`,
D-130) ticks daily with a 4 h randomised delay and runs `acme.sh renew`: certbot renews
through the webroot from 30 days before expiry and does nothing otherwise; a new
certificate is installed and nginx reloaded. Check it:

```bash
sudo systemctl status garda-certs-renew.timer         # active + next-fire time
sudo journalctl -u garda-certs-renew.service -n 50    # recent ticks
cd /opt/securepatrol/infra && sudo make acme-renew    # renew now if due
```

The `CertificateExpiresSoon` alert (21 days before expiry, blackbox probe of 443 and
9443) is the safety net when the timer or the challenge silently fails. Test the renewal
path any time without waiting for the deadline: `sudo sh scripts/acme.sh renew -f`
forces a new certificate now (Let's Encrypt allows 5 duplicate certificates per week — do
not loop it) and prints the new expiry; check with
`echo | openssl s_client -connect $SERVER_HOST:443 -servername $SERVER_HOST 2>/dev/null | openssl x509 -noout -serial -enddate`.

**Backup:** `infra/acme/config` holds the ACME account key and renewal config; it is
git-ignored. Copy it with the rest of `infra/` (the certificate itself can always be
re-issued). Moving to a different `SERVER_HOST` means a new `.env`, a new realm
redirect set (`make keycloak-config`) and a new `acme.sh issue`.

**Tests.** `ci-installer.yml` runs the whole path against Pebble (the ACME test
server) through the test hooks `ACME_SERVER`, `ACME_CA_BUNDLE` and `ACME_ROOT_PEM`.
How the tooling was first verified (Pebble, 2026-11-23, TAQ-10):
[rehearsal-taq-10.md](../rehearsal-taq-10.md).

## Recover a broken certificate

Read `make preflight` first: it names the failure ("missing nginx/certs/cert.pem or
key.pem", "certificate has expired", "nginx/certs/key.pem does not belong to cert.pem",
"certificate SAN does not contain …"). Then run the installer again:
`sudo sh /opt/securepatrol/install.sh`. It finds that the certificate does not pass and
orders a new one (through the webroot while nginx runs, `--standalone` while it is down),
and keeps everything else.
