# TLS and the private CA

GARDA ships with a **private certificate authority**, not a public one from a CA
like Let's Encrypt. The installer generates `ca.pem` on the server, signs the
nginx server certificate from it, and expects every tablet and every operator
PC to trust that one `ca.pem`. See [D-125](decisions/D-125-public-cert-path-private-ca-only-no-public-acme-cert-in-the.md) for
why.

For a public ACME certificate instead, see
[docs/ops/certificates.md](ops/certificates.md).

## Generate `ca.crt`

The installer runs this automatically. To run it by hand:

```sh
cd infra
./scripts/certs.sh                # uses SERVER_HOST from infra/.env
# or:
./scripts/certs.sh my.server.lan  # explicit host
```

This writes `infra/nginx/certs/`:

- `ca.pem` and `ca-key.pem` — the private CA (10 years, name-constrained to
  `SERVER_HOST` + `localhost`, so it cannot be abused to sign a certificate for
  any other host).
- `securepatrol-ca.crt` — a copy of `ca.pem` to install on devices (same bytes,
  different name).
- `cert.pem` and `key.pem` — the nginx server certificate (825 days).

Renew the server certificate from the same CA (devices keep trust):

```sh
./scripts/certs.sh --renew        # new cert.pem / key.pem
docker compose exec nginx nginx -s reload
```

## Install `ca.crt` on operator machines

Install `infra/nginx/certs/securepatrol-ca.crt` (it is the same file as
`ca.pem`) in the operator's trust store, once per PC.

### Windows

1. Double-click `securepatrol-ca.crt` → **Install Certificate**.
2. Pick **Local Machine** → **Place all certificates in the following store** →
   **Browse…** → **Trusted Root Certification Authorities** → **OK** → **Next**
   → **Finish**.
3. Close every browser tab and reopen.

Or, programmatically: `certutil -addstore -f "Root" securepatrol-ca.crt` as
administrator. View in `certmgr.msc` → *Trusted Root Certification Authorities*
→ *Certificates*.

### macOS

1. Double-click `securepatrol-ca.crt`; it opens **Keychain Access**.
2. Add to the **System** keychain (administrator password).
3. Find *GARDA Private CA*, open it, expand **Trust**, set **When using this
   certificate** to **Always Trust**, close the window.

### Linux (Debian / Ubuntu)

```sh
sudo cp securepatrol-ca.crt /usr/local/share/ca-certificates/garda-ca.crt
sudo update-ca-certificates
```

The `.crt` file must be PEM-encoded and have the `.crt` extension (both are
true of `securepatrol-ca.crt`).

### Tablets (Android)

See [docs/ops/tablets.md](ops/tablets.md) and [docs/ops/certificates.md](ops/certificates.md). In short: the release APK bundles
the CA (`mobile/assets/certs/securepatrol-ca.crt`), so a user-installed
certificate is not needed.

## Verify

After installing the CA, prove the chain reaches the server:

```sh
# chain + verify return code (0 = trusted)
openssl s_client -connect "$SERVER_HOST":443 -showcerts </dev/null \
  | grep -E "subject=|issuer=|Verify return code"

# or with curl (should print HTTP/1.1 200 and no certificate warning)
curl -v --cacert infra/nginx/certs/ca.pem "https://$SERVER_HOST/health"
```

The chain should show the server certificate signed by **GARDA Private CA
(\$SERVER_HOST)** and `Verify return code: 0 (ok)`. A `Verify return code: 19
(self signed certificate in certificate chain)` means `ca.pem` is not installed
in the operator's trust store yet.
