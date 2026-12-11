#!/bin/sh
# Renew the nginx leaf when <30 days remain on it and reload nginx (TAQ-10
# PR 3, D-130). Thin wrapper over the hardened scripts/certs.sh (D-129),
# intended to be called from the garda-certs-renew.service unit.
#
# Idempotent: a tick that finds the cert still valid for >=30 days exits 0
# silently (no rotation, no reload). Fail-closed: `set -eu` plus sequential
# ordering means a failed rotation aborts before nginx reload — the previous
# leaf keeps serving traffic.
#   sh infra/scripts/certs-renew-if-due.sh
set -eu
. "$(dirname -- "$0")/lib.sh"

leaf="$INFRA_DIR/nginx/certs/cert.pem"
[ -f "$leaf" ] || die "no leaf at $leaf (run: make certs)"
command -v openssl >/dev/null || die "openssl is required"

# 30 days = 2_592_000 seconds. Returns 0 while the cert is still valid for
# that window (idempotent no-op path).
if openssl x509 -in "$leaf" -noout -checkend 2592000 >/dev/null; then
  exit 0
fi

info "leaf expires in <30 days; rotating"
make -C "$INFRA_DIR" certs-renew
info "reloading nginx"
compose exec -T nginx nginx -s reload
