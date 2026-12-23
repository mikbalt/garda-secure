#!/bin/sh
# Dev and test fixture only (D-197): a private CA + server certificate for a
# stack on localhost (`make up` on a developer PC, ci-e2e-stack.yml) or a test
# name. It refuses any name Let's Encrypt could issue for: a GARDA server gets
# its certificate from install.sh (scripts/acme.sh), never from here.
#   scripts/dev-certs.sh [SERVER_HOST]     (default: SERVER_HOST from infra/.env)
#
# Creates in infra/nginx/certs/:
#   ca.pem / ca-key.pem   the dev CA (name-constrained to SERVER_HOST + localhost);
#                         curl --cacert nginx/certs/ca.pem trusts the stack
#   cert.pem / key.pem    server certificate used by nginx; SAN = SERVER_HOST +
#                         localhost + 127.0.0.1
set -eu
. "$(dirname -- "$0")/lib.sh"

host=${1:-}
if [ -z "$host" ]; then
  [ -f "$INFRA_DIR/.env" ] && load_env "$INFRA_DIR/.env"
  host=${SERVER_HOST:-}
fi
[ -n "$host" ] && [ "$host" != change_me ] || die "usage: $0 <SERVER_HOST> (or set SERVER_HOST in infra/.env)"
case $host in
  localhost|*.localhost|*.test|*.internal) ;;
  *) die "dev certificates are for localhost, *.localhost, *.test and *.internal only; a server gets Let's Encrypt from install.sh (D-197)" ;;
esac
is_hostname "$host" || die "SERVER_HOST must be a DNS name: $host"
command -v openssl >/dev/null || die "openssl is required"

if [ "$host" = localhost ]; then
  san="DNS:localhost,IP:127.0.0.1"
  nc="permitted;DNS:localhost,permitted;IP:127.0.0.1/255.255.255.255"
else
  san="DNS:$host,DNS:localhost,IP:127.0.0.1"
  nc="permitted;DNS:$host,permitted;DNS:localhost,permitted;IP:127.0.0.1/255.255.255.255"
fi

dir="$INFRA_DIR/nginx/certs"
mkdir -p "$dir"
chmod 700 "$dir"
umask 077
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

if [ -f "$dir/ca.pem" ] && [ -f "$dir/ca-key.pem" ]; then
  info "using existing dev CA $dir/ca.pem"
  if ! openssl x509 -in "$dir/ca.pem" -noout -ext nameConstraints 2>/dev/null | grep -q "$host"; then
    die "the existing dev CA is not valid for $host (name constraints). Move nginx/certs/ca*.pem away to create a new one."
  fi
else
  [ ! -f "$dir/cert.pem" ] || die "$dir/cert.pem exists but no dev CA: it is probably a Let's Encrypt certificate. Remove it to use a dev certificate."
  info "creating a dev CA (name-constrained to $host)"
  cat > "$work/ca.cnf" <<EOF
[req]
distinguished_name = dn
prompt = no
x509_extensions = v3_ca
[dn]
O = GARDA
CN = GARDA dev CA ($host)
[v3_ca]
basicConstraints = critical,CA:TRUE,pathlen:0
keyUsage = critical,keyCertSign,cRLSign
subjectKeyIdentifier = hash
nameConstraints = critical,$nc
EOF
  openssl req -x509 -new -nodes -newkey rsa:3072 -sha256 -days 3650 \
    -keyout "$dir/ca-key.pem" -out "$dir/ca.pem" -config "$work/ca.cnf"
fi

info "issuing a dev server certificate for $host"
cat > "$work/server.cnf" <<EOF
[req]
distinguished_name = dn
prompt = no
[dn]
O = GARDA
CN = $host
EOF
cat > "$work/server.ext" <<EOF
basicConstraints = critical,CA:FALSE
keyUsage = critical,digitalSignature,keyEncipherment
extendedKeyUsage = serverAuth
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid,issuer
subjectAltName = $san
EOF
openssl req -new -nodes -newkey rsa:2048 -sha256 \
  -keyout "$work/key.pem" -out "$work/server.csr" -config "$work/server.cnf"
openssl x509 -req -in "$work/server.csr" -sha256 -days 825 \
  -CA "$dir/ca.pem" -CAkey "$dir/ca-key.pem" -CAcreateserial -CAserial "$dir/ca.srl" \
  -extfile "$work/server.ext" -out "$work/cert.pem"
openssl verify -CAfile "$dir/ca.pem" "$work/cert.pem" >/dev/null

mv "$work/key.pem" "$dir/key.pem"
mv "$work/cert.pem" "$dir/cert.pem"
chmod 600 "$dir/key.pem" "$dir/ca-key.pem"
# nginx (root master) and the blackbox exporter read these.
chmod 644 "$dir/cert.pem" "$dir/ca.pem"
chmod 755 "$dir"
info "dev certificate: $(openssl x509 -in "$dir/cert.pem" -noout -subject -enddate | tr '\n' ' ') SAN: $san"
