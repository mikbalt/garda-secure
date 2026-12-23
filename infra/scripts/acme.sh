#!/bin/sh
# The Let's Encrypt certificate of nginx, via certbot (D-067, D-197;
# docs/ops/certificates.md). It is the only certificate a GARDA server has.
# Idempotent; safe to run from a timer.
#   scripts/acme.sh check      staging dry run for ACME_DOMAIN (needs ACME_EMAIL);
#                              installs nothing. Keeps a failing setup off the
#                              production rate limit.
#   scripts/acme.sh issue      the certificate for ACME_DOMAIN (needs ACME_EMAIL);
#                              keeps a valid one (--keep-until-expiring)
#   scripts/acme.sh renew      renew when due (<30 days left); does nothing otherwise
#   scripts/acme.sh renew -f   force a renewal now (renewal test)
# The HTTP-01 challenge is answered by certbot itself on port 80 (--standalone)
# while nginx is not running — install.sh gets the certificate before the stack
# starts — and through nginx's webroot (/.well-known/acme-challenge/) while it
# is; renewals always use the webroot.
# After every issue/renewal the new chain is installed as nginx/certs/cert.pem +
# key.pem (key mode 0600), checked with the preflight rules and loaded with
# `nginx -t && nginx -s reload` when nginx runs. A failed check leaves the
# previous certificate in place. ACME_ROOT_PEM (install.sh: ISRG Root X1) is
# installed as nginx/certs/ca.pem, the root the monitoring probes verify against.
# Settings (environment or infra/.env):
#   ACME_DOMAIN     default SERVER_HOST — must resolve publicly to this server, port 80 open
#   ACME_EMAIL      expiry notices (check and issue)
#   ACME_ROOT_PEM   issuing root to install as nginx/certs/ca.pem
# Test hooks (CI's Pebble server, D-197):
#   ACME_SERVER     default Let's Encrypt production (check: certbot's staging)
#   ACME_CA_BUNDLE  PEM that certbot trusts for ACME_SERVER
#   ACME_DOCKER_ARGS extra `docker run` arguments
#   CERTBOT_IMAGE   default certbot/certbot
# State lives in infra/acme (webroot, certbot config + keys; mode 0700) — back it up
# with the rest of infra/ (the off-site backup already includes .env and nginx/certs).
set -eu
. "$(dirname -- "$0")/lib.sh"
[ -f "$INFRA_DIR/.env" ] && load_env "$INFRA_DIR/.env"

mode=${1:-}
force=""
[ "${2:-}" = "-f" ] && force="--force-renewal"
case "$mode" in check|issue|renew) ;; *) die "usage: $0 check|issue|renew [-f]" ;; esac
domain=${ACME_DOMAIN:-${SERVER_HOST:-}}
is_hostname "$domain" && ! is_ipv4 "$domain" && [ "$domain" != localhost ] \
  || die "ACME_DOMAIN must be a public DNS name (Let's Encrypt does not issue for $domain)"
[ "$mode" = renew ] || [ -n "${ACME_EMAIL:-}" ] || die "set ACME_EMAIL (infra/.env) for the first certificate"
command -v docker >/dev/null || die "docker is required"

acme="$INFRA_DIR/acme"
le="Let's Encrypt"
certs="$INFRA_DIR/nginx/certs"
umask 077
mkdir -p "$acme/webroot" "$acme/config"
chmod 755 "$acme" "$acme/webroot"        # nginx (non-root worker) reads the challenge files

mounts="-v $acme/config:/etc/letsencrypt -v $acme/webroot:/var/www/certbot"
envs=""
if [ -n "${ACME_CA_BUNDLE:-}" ]; then
  [ -f "$ACME_CA_BUNDLE" ] || die "ACME_CA_BUNDLE not found: $ACME_CA_BUNDLE"
  mounts="$mounts -v $ACME_CA_BUNDLE:/acme-ca.pem:ro"
  envs="-e REQUESTS_CA_BUNDLE=/acme-ca.pem"
fi
net=""
if compose ps --status running --services 2>/dev/null | grep -qx nginx; then
  challenge="--webroot -w /var/www/certbot"
else
  # certbot answers on the host's port 80 itself
  challenge="--standalone"
  net="--network host"
fi
# shellcheck disable=SC2086
certbot() { docker run --rm $net $mounts $envs ${ACME_DOCKER_ARGS:-} "${CERTBOT_IMAGE:-certbot/certbot}" "$@"; }

case $mode in
  check)
    # --dry-run talks to Let's Encrypt staging unless a server is given.
    info "dry run for $domain (${ACME_SERVER:-$le staging})"
    # shellcheck disable=SC2086
    certbot certonly --dry-run $challenge -d "$domain" ${ACME_SERVER:+--server "$ACME_SERVER"} \
      --email "$ACME_EMAIL" --agree-tos --no-eff-email --non-interactive
    info "dry run passed: $domain can be validated"
    exit 0 ;;
  issue)
    server=${ACME_SERVER:-https://acme-v02.api.letsencrypt.org/directory}
    info "requesting a certificate for $domain from $server"
    # shellcheck disable=SC2086
    certbot certonly $challenge -d "$domain" --server "$server" \
      --email "$ACME_EMAIL" --agree-tos --no-eff-email --non-interactive --keep-until-expiring ;;
  renew)
    info "certbot renew (${ACME_SERVER:-$le})"
    # The webroot overrides a standalone first issue stored in the renewal config.
    # shellcheck disable=SC2086
    certbot renew --webroot -w /var/www/certbot --non-interactive --no-random-sleep-on-renew \
      ${ACME_SERVER:+--server "$ACME_SERVER"} $force ;;
esac

live="$acme/config/live/$domain"
[ -f "$live/fullchain.pem" ] || die "no certificate in $live — run: $0 issue"
# Same checks as scripts/preflight.sh, before anything is replaced.
openssl x509 -in "$live/fullchain.pem" -noout -checkhost "$domain" | grep -q 'does match' || die "certificate does not cover $domain"
[ "$(openssl x509 -in "$live/fullchain.pem" -noout -pubkey | openssl sha256)" = "$(openssl pkey -in "$live/privkey.pem" -pubout | openssl sha256)" ] \
  || die "certificate and key do not belong together"
openssl x509 -in "$live/fullchain.pem" -noout -checkend $((7 * 86400)) >/dev/null || die "certificate expires within 7 days"

mkdir -p "$certs"
chmod 755 "$certs"                       # nginx and the blackbox exporter read it
if [ -n "${ACME_ROOT_PEM:-}" ]; then
  [ -f "$ACME_ROOT_PEM" ] || die "ACME_ROOT_PEM not found: $ACME_ROOT_PEM"
  cmp -s "$ACME_ROOT_PEM" "$certs/ca.pem" || { cp "$ACME_ROOT_PEM" "$certs/ca.pem.new" && chmod 644 "$certs/ca.pem.new" && mv "$certs/ca.pem.new" "$certs/ca.pem"; }
fi
if cmp -s "$live/fullchain.pem" "$certs/cert.pem"; then
  info "nginx/certs/cert.pem is already current ($(openssl x509 -in "$certs/cert.pem" -noout -enddate))"
  exit 0
fi
[ -f "$certs/ca.pem" ] && openssl verify -CAfile "$certs/ca.pem" -untrusted "$live/fullchain.pem" "$live/fullchain.pem" >/dev/null 2>&1 \
  || die "chain does not verify against nginx/certs/ca.pem — pass ACME_ROOT_PEM=<issuing root>"
cp "$live/fullchain.pem" "$certs/cert.pem.new"; cp "$live/privkey.pem" "$certs/key.pem.new"
chmod 644 "$certs/cert.pem.new"; chmod 600 "$certs/key.pem.new"
mv "$certs/cert.pem.new" "$certs/cert.pem"; mv "$certs/key.pem.new" "$certs/key.pem"
info "installed $(openssl x509 -in "$certs/cert.pem" -noout -subject -enddate | tr '\n' ' ')"
if [ "$challenge" != "--standalone" ]; then
  compose exec -T nginx nginx -t && compose exec -T nginx nginx -s reload
  info "nginx reloaded"
fi
