#!/bin/sh
# Swap the previous leaf (nginx/certs/prev/*.prev) back into place after a bad
# rotation (TAQ-10 PR 2, D-129). Single-slot rollback: the prev/ files are moved
# into place and the slot is empty afterwards — a second rollback needs another
# rotation first. Verifies the previous leaf against the CA and that cert/key
# match before touching the live leaf; fails closed otherwise.
#   sh scripts/certs-restore-previous.sh
# After this, reload nginx:  docker compose exec nginx nginx -s reload
# (`make certs-restore-previous` does both.)
set -eu
. "$(dirname -- "$0")/lib.sh"

dir="$INFRA_DIR/nginx/certs"
pcert="$dir/prev/cert.pem.prev"
pkey="$dir/prev/key.pem.prev"
[ -f "$pcert" ] && [ -f "$pkey" ] || die "no previous leaf at $dir/prev/ — nothing to restore"
command -v openssl >/dev/null || die "openssl is required"
[ -f "$dir/ca.pem" ] || die "missing $dir/ca.pem — cannot verify the previous leaf"

openssl verify -CAfile "$dir/ca.pem" "$pcert" >/dev/null \
  || die "previous leaf $pcert does not verify against $dir/ca.pem"
cpub=$(openssl x509 -in "$pcert" -noout -pubkey 2>/dev/null | openssl sha256)
kpub=$(openssl pkey -in "$pkey" -pubout 2>/dev/null | openssl sha256)
[ "$cpub" = "$kpub" ] || die "previous leaf: $pkey does not belong to $pcert"

mv "$pcert" "$dir/cert.pem"
mv "$pkey"  "$dir/key.pem"
chmod 644 "$dir/cert.pem"
chmod 600 "$dir/key.pem"
info "restored previous leaf: $(openssl x509 -in "$dir/cert.pem" -noout -subject -enddate | tr '\n' ' ')"
echo "    Reload nginx to pick it up:  docker compose exec nginx nginx -s reload"
