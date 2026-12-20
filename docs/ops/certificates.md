# Certificates (INF-D3, INF-N5)

`make certs` creates a **private CA** (`nginx/certs/ca.pem`, 10 years, name-constrained
to `SERVER_HOST` + localhost, so it cannot be used to impersonate other websites) and a
server certificate (`cert.pem`/`key.pem`, 825 days, SAN = `SERVER_HOST` + localhost).

Install the CA once per device (file `nginx/certs/securepatrol-ca.crt`):
* **Android tablets:** the GARDA app does **not** trust user-installed CAs
  (Dart's TLS ignores the Android store, and user CAs would allow interception). Bundle
  the CA into the APK instead: GitHub secret `SECUREPATROL_CA_PEM` = contents of
  `securepatrol-ca.crt` (the release job writes it to `mobile/assets/certs/`), or copy it
  there before a local build — see [Tablets](tablets.md#kiosk--mdm-setup-dedicated-device). Installing it in Android settings is only needed
  for the tablet's browser.
* **Windows:** double-click → *Install certificate → Local machine → Trusted Root
  Certification Authorities*.
* **macOS:** Keychain Access → System → import → *Always trust*.
* Firefox uses its own store: *Settings → Certificates → Import*.

**Renewal:** the `CertificateExpiresSoon` alert fires 21 days before expiry. Run
`make certs-renew` (new server certificate from the same CA — devices need no change);
it reloads nginx. The CA itself lasts 10 years. Rotation is automated by the
`garda-certs-renew.timer` systemd unit (D-130); see *Rotate the leaf* below for the
full automatic + manual + rollback story.

## Rotate the leaf (automatic and manual)

The systemd unit `garda-certs-renew.timer` (installed by `install.sh`, D-130) ticks
daily with a 4 h randomised delay and runs `infra/scripts/certs-renew-if-due.sh`.
The wrapper checks the live leaf with `openssl x509 -checkend 2592000` (30 days):
if the cert is still valid for ≥ 30 days it exits 0 silently, otherwise it calls
`make certs-renew` and then `docker compose exec -T nginx nginx -s reload`. Sequential
ordering under `set -eu` means a failed rotation aborts before the reload, so nginx
keeps serving the previous leaf. The 9-day head-room before the `CertificateExpiresSoon`
alert (< 21 d) absorbs a few failed ticks without waking anyone up.

Check the timer on the host:

```sh
sudo systemctl status garda-certs-renew.timer         # active + next-fire time
sudo systemctl list-timers garda-certs-renew.timer
sudo journalctl -u garda-certs-renew.service -n 50    # recent ticks
```

Force a rotation by hand (after a planned `SERVER_HOST` change, to prove
recovery, or if the timer has been disabled on this box):

```sh
cd /opt/securepatrol/infra
sudo make certs-renew                                 # new leaf from the existing CA
sudo docker compose exec nginx nginx -s reload        # pick up the new leaf
sudo make preflight                                   # SAN, key match, chain, expiry
```

`make certs-renew` (via `scripts/certs.sh --renew`, D-129) copies the live
`cert.pem` + `key.pem` into `nginx/certs/prev/*.prev` (dir mode `0700`, key
mode `0600`) before the atomic `mv` installs the new pair. Tablets and operator
PCs that already trust `ca.pem` need no change — only the leaf rotates.

**Rollback a bad rotation.** When the new leaf is broken (wrong SAN after a
`SERVER_HOST` edit, corrupt, `nginx -t` fails after reload), swap the previous
slot back:

```sh
cd /opt/securepatrol/infra
sudo make certs-restore-previous                      # verify + mv prev/*.prev back + reload
sudo make preflight
```

`make certs-restore-previous` verifies the previous leaf against `ca.pem` and
that `cert.pem.prev` and `key.pem.prev` match before touching the live leaf;
it fails closed if either check does not pass. The `prev/` slot is single-slot
and empty after a successful rollback, so a second rollback needs another
rotation first.

## Rotate the private CA (rare, 10-year-per-box event)

The CA (`nginx/certs/ca.pem`, D-125) is a 10-year private CA. Rotation is
**not automated** — it is a planned maintenance window that re-trusts every
tablet and admin PC. Expect this at most once per box lifetime, or unplanned
if the CA key is suspected compromised.

The shipped `scripts/certs.sh` creates a CA + leaf but does **not** cross-sign
a new CA against the old one. The procedure below uses raw `openssl` and keeps
the old CA trusted on nginx through a dual-trust window so devices still mid
reinstall of `ca.crt` keep working.

1. **Back up the old CA** so a rollback is possible:

    ```sh
    cd /opt/securepatrol/infra/nginx/certs
    sudo cp ca.pem     ca.pem.old
    sudo cp ca-key.pem ca-key.pem.old
    ```

2. **Generate a new CA** with the same name constraints as `scripts/certs.sh`.
   Pick the `permitted;DNS:` or `permitted;IP:.../255.255.255.255` form that
   `scripts/certs.sh` would pick for this `SERVER_HOST` (DNS for a hostname,
   IP for an IPv4 literal — see `is_ipv4` / `is_hostname` in `certs.sh`):

    ```sh
    sudo openssl req -x509 -new -nodes -newkey rsa:3072 -sha256 -days 3650 \
      -subj "/O=GARDA/CN=GARDA Private CA (<SERVER_HOST>) <year>" \
      -keyout new-ca-key.pem -out new-ca.pem \
      -addext "basicConstraints=critical,CA:TRUE,pathlen:0" \
      -addext "keyUsage=critical,keyCertSign,cRLSign" \
      -addext "nameConstraints=critical,permitted;DNS:<SERVER_HOST>,permitted;DNS:localhost,permitted;IP:127.0.0.1/255.255.255.255"
    sudo chmod 600 new-ca-key.pem
    sudo chmod 644 new-ca.pem
    ```

3. **Install a dual-trust bundle** on nginx (old CA + new CA together) so
   nginx serves the existing leaf while both roots verify:

    ```sh
    sudo sh -c 'cat ca.pem.old new-ca.pem > ca.pem'
    sudo docker compose exec nginx nginx -s reload
    ```

4. **Issue a new leaf signed by the new CA.** Reuse the SAN and extension
   block from `scripts/certs.sh:82-103` as the template (same `subjectAltName`,
   same `basicConstraints`, same `keyUsage`, same `extendedKeyUsage=serverAuth`)
   and sign with `openssl x509 -req -CA new-ca.pem -CAkey new-ca-key.pem`.
   Capture the current pair into `prev/` first so a rollback is one `make`
   away:

    ```sh
    sudo mkdir -p prev && sudo chmod 700 prev
    sudo cp cert.pem prev/cert.pem.prev && sudo chmod 644 prev/cert.pem.prev
    sudo cp key.pem  prev/key.pem.prev  && sudo chmod 600 prev/key.pem.prev
    # ... openssl req + openssl x509 -req -CA new-ca.pem -CAkey new-ca-key.pem ...
    sudo mv new-cert.pem cert.pem && sudo chmod 644 cert.pem
    sudo mv new-key.pem  key.pem  && sudo chmod 600 key.pem
    sudo docker compose exec nginx nginx -s reload
    sudo make preflight
    ```

5. **Re-trust the new CA on every client.** The *new-CA-only* `new-ca.pem`
   (not the dual bundle) is the file operators install on their PCs; the APK
   bundles the same bytes. Follow [docs/tls-ca.md](../tls-ca.md) for the per-OS
   install steps (Windows / macOS / Linux / Firefox) — **do not** duplicate
   those steps here. Tablets get a new APK:
   `SECUREPATROL_CA_PEM = new CA bytes` in the release job, or copy
   `new-ca.pem` to `mobile/assets/certs/securepatrol-ca.crt` before a local
   build (see [Tablets](tablets.md#kiosk--mdm-setup-dedicated-device)).

6. **Drop the old CA from the bundle** once every client trusts the new one:

    ```sh
    sudo cp new-ca.pem ca.pem
    sudo cp new-ca.pem securepatrol-ca.crt
    sudo mv new-ca-key.pem ca-key.pem && sudo chmod 600 ca-key.pem
    sudo docker compose exec nginx nginx -s reload
    sudo make preflight
    sudo rm ca.pem.old ca-key.pem.old                 # or archive off-box
    ```

Rollback window: while the dual-trust bundle is live (step 3 through step 6),
a client that still trusts only the old CA keeps working. If a problem
surfaces after step 6, restore `ca.pem.old` + `ca-key.pem.old` and the
previous leaf from `prev/` (`make certs-restore-previous`), then reload nginx.

Automating cross-signed CA rotation in `scripts/certs.sh` is TBD — this
10-year event does not justify a `--rotate-ca` switch today.

## Recover a locked-out box

The leaf is missing, has the wrong SAN, has expired, or `nginx -t` fails after
a reload — the box answers nothing on `:443` / `:9443` and tablets refuse the
connection. Order of recovery, cheapest first:

1. **Previous-leaf swap.** If `nginx/certs/prev/*.prev` exists, roll back:

    ```sh
    cd /opt/securepatrol/infra
    sudo make certs-restore-previous
    sudo make preflight
    ```

   The `prev/` slot is populated by every automatic or manual rotation
   (D-129). `make preflight` prints *"previous leaf present (rollback: make
   certs-restore-previous)"* when the slot is populated, and warns on a
   `prev/` directory whose mode has drifted from `0700`
   (`infra/scripts/preflight.sh:179-188`).

2. **Re-issue from the existing CA.** If there is no `prev/` slot (first
   boot before any rotation, or the slot was already consumed):

    ```sh
    cd /opt/securepatrol/infra
    sudo make certs-renew                             # new leaf from ca.pem / ca-key.pem
    sudo docker compose exec nginx nginx -s reload
    sudo make preflight
    ```

   `ca.pem` and `ca-key.pem` must still be on the box; clients that trust
   the CA keep trust through this step.

3. **Re-issue the CA + leaf from scratch.** If `ca-key.pem` is also lost or
   corrupt, the only option left is `make certs` (no `--renew`), which
   regenerates both CA and leaf. Every tablet and admin PC then needs the
   new `ca.crt` reinstalled — follow [docs/tls-ca.md](../tls-ca.md):

    ```sh
    cd /opt/securepatrol/infra
    # Move the broken CA aside so certs.sh creates a fresh one (it refuses to
    # overwrite an existing ca.pem — see certs.sh:52-57).
    sudo mv nginx/certs/ca.pem     nginx/certs/ca.pem.broken     2>/dev/null || true
    sudo mv nginx/certs/ca-key.pem nginx/certs/ca-key.pem.broken 2>/dev/null || true
    sudo make certs
    sudo docker compose exec nginx nginx -s reload
    ```

   This is the same work as *Rotate the private CA* above without the
   dual-trust window — plan for the fleet re-install.

Before rebuilding, read `make preflight`: the warnings pinpoint the exact
failure mode ("missing nginx/certs/cert.pem or key.pem", "certificate has
expired", "nginx/certs/key.pem does not belong to cert.pem", "certificate
SAN does not contain …") and already name the right command
(`infra/scripts/preflight.sh:152-190`).

## Public certificate (Let's Encrypt) — production TLS

Use this instead of the private CA when the server has a **public DNS name** (e.g.
`patrol.example.co.id`, `SERVER_HOST` in `.env`) and port 80 is reachable from the
internet. Browsers then need no CA installation and tablets need no bundled CA. nginx
serves the same `nginx/certs/cert.pem` + `key.pem` on 443 and 9443 (photo links), so one
certificate covers both. Let's Encrypt does not issue for IP addresses or `localhost`.

**First issue** (the stack is running; nginx answers `/.well-known/acme-challenge/` from
`infra/acme/webroot` on port 80 — `docker-compose.app.yml` mounts it):

```bash
cd /opt/securepatrol/infra
# 1. Dry run against Let's Encrypt staging (untrusted test CA; no rate limits to worry about):
ACME_EMAIL=ops@example.co.id ACME_SERVER=https://acme-staging-v02.api.letsencrypt.org/directory \
  sh scripts/acme.sh issue    # the staging root is not trusted: it stops at "chain does not verify" - expected
# 2. Real certificate. Download the issuing root once (https://letsencrypt.org/certificates/,
#    "ISRG Root X1", PEM) and pass it: it becomes nginx/certs/ca.pem for the probes.
rm -rf acme/config           # forget the staging account/cert
ACME_EMAIL=ops@example.co.id ACME_ROOT_PEM=/path/to/isrgrootx1.pem make acme-issue
make preflight               # SAN, key match, chain against ca.pem, expiry
```

`scripts/acme.sh` runs certbot in a container, checks the result with the same rules
as `make preflight` (name, key, chain, ≥ 7 days left) **before** it replaces anything,
installs `cert.pem`/`key.pem` (key stays `0600`) and does `nginx -t && nginx -s reload`
(no downtime). If any check fails the previous certificate stays in place. Skip step 1 if
you are confident; staging only proves DNS, port 80 and the webroot.

Prerequisites that cannot be scripted: the DNS `A`/`AAAA` record points at the server;
port 80 (and 443/9443) are open in the firewall/NAT from the internet; `ADMIN_ALLOW_CIDRS`
does not matter for the challenge path. If port 80 cannot be opened, use a DNS-01
certbot plugin instead (not covered here).

**Renewal.** Let's Encrypt certificates last 90 days; certbot renews from 30 days
before expiry. Add a cron job on the host (twice a day is the Let's Encrypt
recommendation; `renew` does nothing while the certificate is not due):

```cron
17 3,15 * * *  cd /opt/securepatrol/infra && make acme-renew >> /var/log/garda-acme.log 2>&1
```

The `CertificateExpiresSoon` alert (21 days before expiry, blackbox probe of 443 and
9443) is the safety net when cron or the challenge silently fails. Test the renewal
path any time without waiting for the deadline: `sh scripts/acme.sh renew -f` forces a
new certificate now (Let's Encrypt allows 5 duplicate certificates per week — do not
loop it) and prints the new expiry; check with
`echo | openssl s_client -connect $SERVER_HOST:443 -servername $SERVER_HOST 2>/dev/null | openssl x509 -noout -serial -enddate`.

**Backup:** `infra/acme/config` holds the ACME account key and renewal config; it is
git-ignored. Copy it with the rest of `infra/` (the certificate itself can always be
re-issued). Rotating to a different `SERVER_HOST` means a new `.env`, a new realm
redirect set (`make keycloak-config`) and a new `acme.sh issue`.

**Tablets.** The APK embeds a CA (`SECUREPATROL_CA_PEM`, [Tablets](tablets.md#kiosk--mdm-setup-dedicated-device)). With a Let's Encrypt
certificate leave that secret empty so the app trusts the system store, or put ISRG Root X1
in it. Switching an installed fleet from the private CA to Let's Encrypt: ship an APK that
trusts both first, then switch the server certificate.

How the tooling was verified (Pebble, 2026-11-23, TAQ-10): [rehearsal-taq-10.md](../rehearsal-taq-10.md).
