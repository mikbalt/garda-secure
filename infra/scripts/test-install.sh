#!/bin/sh
# Tests for ../../install.sh (TAQ-35, TAQ-156 / D-197). Runs anywhere with sh,
# make, openssl and git: docker, apt-get, ss, curl, ... are stubs and PATH
# holds nothing else, so nothing is installed or started. The stubbed docker
# plays certbot (signing with a test root that stands in for Let's Encrypt,
# through the ACME_ROOT_PEM test hook) and kcadm. The real run is
# ci-installer.yml (Pebble as the ACME server).
#   sh infra/scripts/test-install.sh
set -eu
repo=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
tmp=$(mktemp -d)
tmp=$(CDPATH='' cd -- "$tmp" && pwd -P)
trap 'rm -rf "$tmp"' EXIT

# ── toolbox: the only real programs the installer can see ───────────────────
tools="$tmp/tools"
mkdir -p "$tools"
for t in sh head dirname basename mktemp openssl make git grep sed awk cut tr cat cp mv rm mkdir chmod \
         date head tail wc od sort ln ls stat env sleep touch find printf cmp; do
  p=$(command -v "$t" 2>/dev/null) || continue
  case $p in /*) ln -sf "$p" "$tools/$t" ;; esac
done
real_make=$(command -v make)

stubs="$tmp/stubs-template"
mkdir -p "$stubs"
stub() { # name, body
  printf '#!/bin/sh\n%s\n' "$2" > "$stubs/$1"
  chmod +x "$stubs/$1"
}
stub id 'echo "${STUB_UID:-0}"'
stub uname 'case $1 in -m) echo "${STUB_ARCH:-x86_64}" ;; *) echo Linux ;; esac'
stub df 'printf "Filesystem 1024-blocks Used Available Capacity Mounted\n/dev/stub 0 0 %s 0%% /\n" "$((${STUB_DISK_GB:-100} * 1048576))"'
stub ss '[ -z "${STUB_BUSY:-}" ] || for b in $(echo "$STUB_BUSY" | tr , " "); do printf "LISTEN 0 4096 %s 0.0.0.0:* users:((\"apache2\",pid=7,fd=4))\n" "$b"; done'
stub getent 'exit 2'
stub hostname 'echo 192.0.2.10'
stub systemctl 'echo "systemctl $*" >> "$STUB_LOG"'
stub dpkg 'echo amd64'
# Public IP (Cloudflare trace) and public DNS (DoH) answer with STUB_PUBLIC_IP /
# STUB_DNS_A; STUB_DNS_A= (empty) means no A record.
stub curl 'echo "curl $*" >> "$STUB_LOG"
case "$*" in
  *cdn-cgi/trace*) [ -z "${STUB_NO_IP:-}" ] || exit 7; echo "ip=${STUB_PUBLIC_IP:-198.51.100.20}"; exit 0 ;;
  *dns-query*) a=${STUB_DNS_A-198.51.100.20}
    if [ -n "$a" ]; then printf "{\"Status\":0,\"Answer\":[{\"name\":\"h\",\"type\":1,\"TTL\":300,\"data\":\"%s\"}]}\n" "$a"
    else printf "{\"Status\":3}\n"; fi
    exit 0 ;;
esac
[ "${STUB_HEALTH:-ok}" = ok ] || case "$*" in *--connect-to*) exit 22 ;; esac
if [ -n "${STUB_UNREACHABLE:-}" ]; then case "$*" in *"$STUB_UNREACHABLE"*) exit 7 ;; esac; fi
out=; while [ $# -gt 0 ]; do [ "$1" != -o ] || out=$2; shift; done
case $out in ""|/dev/null) ;; *) : > "$out" ;; esac'
stub ip 'for r in $(echo "${STUB_ROUTES:-192.0.2.0/24}" | tr , " "); do echo "$r dev eth0 scope link"; done'
# apt-get "installs" docker by dropping the docker stub into the PATH.
stub apt-get 'echo "apt-get $*" >> "$STUB_LOG"
case " $* " in
  *" update "*) [ -z "${STUB_APT_FAIL:-}" ] || [ ! -f "$GARDA_APT_DIR/sources.list.d/docker.list" ] || exit 100 ;;
  *" docker-ce "*) cp "$STUB_DOCKER" "$STUB_BIN/docker" ;;
esac'
# docker run = certbot: certonly signs a leaf for -d with the test ACME root
# into the -v ...:/etc/letsencrypt mount. kcadm keeps the owner in owner.json.
stub docker 'case "$*" in
  info) [ "${STUB_DAEMON:-up}" = up ] ;;
  "info --format "*) echo "${STUB_DOCKER_ROOT:-/var/lib/docker}" ;;
  "buildx version") [ "${STUB_BUILDX:-ok}" = ok ] ;;
  "compose version --short") echo "${STUB_COMPOSE:-2.39.1}" ;;
  "compose ps --status running --services") echo postgres ;;
  "compose exec -T postgres pg_dump "*) echo "docker pg_dump" >> "$STUB_LOG"; [ -z "${STUB_DUMP_FAIL:-}" ] || exit 1; echo dump ;;
  "network ls "*) [ -z "${STUB_NETWORK:-}" ] || echo net1 ;;
  "volume ls "*) [ -z "${STUB_VOLUMES:-}" ] || printf "%s\n" $STUB_VOLUMES ;;
  "ps -a "*) [ -z "${STUB_STACK_DIR:-}" ] || echo "$STUB_STACK_DIR" ;;
  "ps -q "*) [ -z "${STUB_RUNNING:-}" ] || echo abc123 ;;
  "run --rm "*)
    echo "docker run $*" >> "$STUB_LOG"
    case " $* " in *" certonly "*) ;; *) exit 0 ;; esac
    [ -z "${STUB_ACME_FAIL:-}" ] || { echo "certbot: Some challenges have failed."; exit 1; }
    case " $* " in *" --dry-run "*) exit 0 ;; esac
    cfg= dom= prev=
    for a in "$@"; do
      case $prev in -v) case $a in *:/etc/letsencrypt) cfg=${a%:/etc/letsencrypt} ;; esac ;; -d) dom=$a ;; esac
      prev=$a
    done
    live=$cfg/live/$dom
    mkdir -p "$live"
    printf "[req]\ndistinguished_name=dn\nprompt=no\n[dn]\nCN=%s\n[ext]\nsubjectAltName=DNS:%s\n" "$dom" "$dom" > "$live/cnf"
    openssl req -new -nodes -newkey rsa:2048 -config "$live/cnf" -keyout "$live/privkey.pem" -out "$live/csr" 2>/dev/null
    openssl x509 -req -in "$live/csr" -CA "$STUB_ACME_ROOT" -CAkey "$STUB_ACME_ROOT_KEY" -set_serial "$$" \
      -days "${STUB_CERT_DAYS:-90}" -extfile "$live/cnf" -extensions ext -out "$live/fullchain.pem" 2>/dev/null ;;
  "compose exec -T keycloak sh -c "*) echo "docker kcadm login" >> "$STUB_LOG" ;;
  "compose exec -T keycloak /opt/keycloak/bin/kcadm.sh get users "*)
    echo "docker kcadm get users $*" >> "$STUB_LOG"
    if [ ! -f "$STUB_BIN/../owner.json" ]; then echo "[ ]"
    elif [ -n "${STUB_OWNER_DONE:-}" ]; then echo "[ { \"id\" : \"u-1\", \"requiredActions\" : [ ] } ]"
    else echo "[ { \"id\" : \"u-1\", \"requiredActions\" : [ \"UPDATE_PASSWORD\" ] } ]"; fi ;;
  "compose exec -T keycloak /opt/keycloak/bin/kcadm.sh create users "*)
    echo "docker kcadm create users $*" >> "$STUB_LOG"; cat > "$STUB_BIN/../owner.json" ;;
  *) echo "docker $*" >> "$STUB_LOG" ;;
esac'
# make env is real (it is what must not overwrite); the rest needs a stack.
stub make 'for a in "$@"; do case $a in env|preflight|up) target=$a ;; esac; done
echo "make $target" >> "$STUB_LOG"
if read -r leaked; then echo "stdin leaked: $leaked" >> "$STUB_LOG"; fi
[ "${STUB_MAKE_FAIL:-}" != "$target" ] || { echo "boom from $target"; exit 2; }
case $target in env) exec '"$real_make"' "$@" ;; esac'

# ── fixtures ────────────────────────────────────────────────────────────────
printf 'ID=ubuntu\nVERSION_ID="24.04"\nVERSION_CODENAME=noble\n' > "$tmp/ubuntu"
printf 'ID=ubuntu\nVERSION_ID="22.04"\nVERSION_CODENAME=jammy\n' > "$tmp/ubuntu2204"
printf 'ID=debian\nVERSION_ID="12"\n' > "$tmp/debian"
echo 'MemTotal:       16384000 kB' > "$tmp/mem16g"
echo 'MemTotal:        2000000 kB' > "$tmp/mem2g"
# Stands in for ISRG Root X1 (ACME_ROOT_PEM), like Pebble's root in CI.
printf '[req]\ndistinguished_name=dn\nprompt=no\nx509_extensions=ca\n[dn]\nCN=Test ACME Root\n[ca]\nbasicConstraints=critical,CA:TRUE\nkeyUsage=critical,keyCertSign,cRLSign\n' > "$tmp/root.cnf"
openssl req -x509 -new -nodes -newkey rsa:2048 -sha256 -days 3650 -config "$tmp/root.cnf" \
  -keyout "$tmp/acme-root.key" -out "$tmp/acme-root.pem" 2>/dev/null
printf 'Owner-pass-2026\n' > "$tmp/owner-pw"
printf 'weak\n' > "$tmp/weak-pw"
printf 'smtp-s3cret-value\n' > "$tmp/smtp-pw"
printf 'file-pat\n' > "$tmp/ghcr-token"

# A git repository holding what a clone of the product needs.
src="$tmp/src"
mkdir -p "$src/infra"
cp "$repo/install.sh" "$src/" 2>/dev/null || : > "$src/install.sh"
cp -R "$repo/infra/Makefile" "$repo/infra/.env.example" "$repo/infra/scripts" "$src/infra/"
git -C "$src" init -q
git -C "$src" add -A
commit() { git -C "$src" -c user.name=t -c user.email=t@example.invalid commit -qm "$1"; }
commit src
old_ref=$(git -C "$src" rev-parse HEAD)
echo newer > "$src/NEWER"
git -C "$src" add -A
commit newer

fails=0
n=0
new_case() { # name
  name=$1
  n=$((n + 1))
  case_dir="$tmp/case$n"
  mkdir -p "$case_dir/bin" "$case_dir/offsite"
  cp "$stubs"/* "$case_dir/bin/"
  log="$case_dir/calls"
  out="$case_dir/out"
  : > "$log"
  root="$case_dir/opt"
}
base_env() {
  echo PATH="$case_dir/bin:$tools" HOME="$case_dir" TMPDIR="$case_dir" \
    STUB_LOG="$log" STUB_BIN="$case_dir/bin" STUB_DOCKER="$stubs/docker" \
    STUB_ACME_ROOT="$tmp/acme-root.pem" STUB_ACME_ROOT_KEY="$tmp/acme-root.key" ACME_ROOT_PEM="$tmp/acme-root.pem" \
    GARDA_OS_RELEASE="$tmp/ubuntu" GARDA_MEMINFO="$tmp/mem16g" GARDA_RETRY_SECONDS=0 GARDA_HEALTH_TIMEOUT=0 \
    GARDA_APT_DIR="$case_dir/apt"
}
# run [VAR=value ...] -- [installer args]: piped to sh like `curl ... | sudo sh`
run() {
  vars=""
  while [ "$1" != -- ]; do vars="$vars $1"; shift; done
  shift
  rc=0
  # shellcheck disable=SC2046,SC2086 # the VAR=value lists are split on purpose
  env -i $(base_env) $vars \
    sh -s -- --repo "$src" --dir "$root" "$@" < "$repo/install.sh" > "$out" 2>&1 || rc=$?
}
bad() { echo "FAIL $name: $*"; sed 's/^/     | /' "$out"; fails=$((fails + 1)); }
status() { [ "$rc" = "$1" ] || bad "exit $rc, expected $1"; }
says() { grep -qiE -- "$1" "$out" || bad "output lacks: $1"; }
quiet() { ! grep -qiE -- "$1" "$out" || bad "output must not say: $1"; }
called() { grep -qE -- "$1" "$log" || bad "not called: $1"; }
not_called() { ! grep -qE -- "$1" "$log" || bad "must not call: $1"; }
line_of() { grep -nE -- "$1" "$log" | head -n 1 | cut -d: -f1; }
untouched() { [ ! -e "$root" ] || bad "$root was created"; not_called '^(make|apt-get)'; }

envfile() { echo "$root/infra/.env"; }
pwfile() { echo "$root/infra/secrets/owner-password"; }
owner_args="--owner-email owner@example.co.id --ghcr-token test-pat"
install_ok() {
  # shellcheck disable=SC2086
  run -- --host patrol.example.co.id $owner_args --offsite "$case_dir/offsite" "$@"
}
cert_serial() { openssl x509 -in "$root/infra/nginx/certs/cert.pem" -noout -serial 2>/dev/null; }

# ── host checks: explain, change nothing ────────────────────────────────────
new_case "healthy host, --check"
run -- --host patrol.example.co.id --check
status 0; says 'pemeriksaan server lulus'; says 'DNS publik: patrol\.example\.co\.id -> 198\.51\.100\.20'; untouched

new_case "not root"
run STUB_UID=1000 -- --host patrol.example.co.id
status 2; says 'sudo'; untouched

new_case "not Ubuntu"
run GARDA_OS_RELEASE="$tmp/debian" -- --host patrol.example.co.id
status 2; says 'GAGAL.*Ubuntu'; untouched

new_case "other Ubuntu release warns only"
run GARDA_OS_RELEASE="$tmp/ubuntu2204" -- --host patrol.example.co.id --check
status 0; says 'PERINGATAN.*22\.04'

new_case "unsupported CPU"
run STUB_ARCH=armv7l -- --host patrol.example.co.id
status 2; says 'GAGAL.*armv7l'; untouched

new_case "no --host on a fresh server"
run --
status 2; says 'GAGAL.*--host wajib'; untouched

new_case "--host with a scheme"
run -- --host https://patrol.example.co.id
status 2; says 'GAGAL.*tanpa https'; untouched

for h in 10.1.2.3 203.0.113.7; do
  new_case "--host $h: an IP address is refused (D-197)"
  run -- --host "$h" $owner_args
  status 2; says 'GAGAL.*bukan alamat IP'; untouched
done
for h in localhost patrol server-1.lan nas.local garda.internal; do
  new_case "--host $h: a local name is refused (D-197)"
  run -- --host "$h" $owner_args
  status 2; says 'GAGAL.*nama jaringan lokal'; untouched
done

new_case "DNS points elsewhere: both addresses are printed, nothing changes"
run STUB_DNS_A=203.0.113.99 -- --host patrol.example.co.id $owner_args
status 2; says 'GAGAL.*203\.0\.113\.99.*198\.51\.100\.20'; untouched

new_case "no A record in public DNS"
run STUB_DNS_A= -- --host patrol.example.co.id $owner_args
status 2; says 'GAGAL.*record A'; untouched

new_case "public IP cannot be found"
run STUB_NO_IP=1 -- --host patrol.example.co.id $owner_args
status 2; says 'GAGAL.*IP publik'; untouched

new_case "all failures are listed together"
run GARDA_MEMINFO="$tmp/mem2g" STUB_DISK_GB=3 STUB_BUSY="0.0.0.0:80,0.0.0.0:443,127.0.0.1:5432" -- --host patrol.example.co.id
status 2; says 'GAGAL.*memori'; says 'GAGAL.*disk'; says 'GAGAL.*port 80.*apache2'; says 'GAGAL.*port 443.*apache2'
says 'GAGAL.*port 5432'; says 'GAGAL.*--owner-email'; untouched

new_case "busy ports are ignored when our own stack runs"
run STUB_BUSY="0.0.0.0:443" STUB_RUNNING=1 -- --host patrol.example.co.id --check
status 0; quiet 'port 443'

new_case "another listener address does not clash with a localhost-only port"
run STUB_BUSY="10.1.2.3:9000" -- --host patrol.example.co.id --check
status 0

new_case "old Docker Compose is reported, not replaced"
run STUB_COMPOSE=2.20.0 -- --host patrol.example.co.id
status 2; says 'GAGAL.*2\.20\.0.*2\.24'; untouched

new_case "Docker daemon down"
run STUB_DAEMON=down -- --host patrol.example.co.id
status 2; says 'GAGAL.*daemon'; untouched

new_case "data volumes without .env: never generate new secrets over them"
run STUB_VOLUMES=infra_pgdata -- --host patrol.example.co.id
status 2; says 'GAGAL.*infra_pgdata'; says 'pulihkan'; untouched

new_case "a stack installed from another directory is not taken over"
run STUB_STACK_DIR=/srv/other/infra -- --host patrol.example.co.id
status 2; says 'GAGAL.*/srv/other'; untouched

new_case "target directory holds something else"
mkdir -p "$root" && echo keep > "$root/file"
run -- --host patrol.example.co.id
status 2; says 'GAGAL.*bukan checkout GARDA'; not_called '^(make|apt-get)'
[ "$(cat "$root/file")" = keep ] || bad "file changed"

# ── first-run inputs (D-197): flags or GARDA_* variables, checked up front ──
new_case "no --owner-email on a first install"
run -- --host patrol.example.co.id --ghcr-token test-pat
status 2; says 'GAGAL.*--owner-email'; untouched

for e in 'not-an-email' 'a@b' 'own"er@example.co.id' 'owner@exa mple.co.id'; do
  new_case "invalid --owner-email $e"
  run -- --host patrol.example.co.id --ghcr-token test-pat --owner-email "$e"
  status 2; says 'GAGAL.*--owner-email'; untouched
done

new_case "invalid --acme-email"
run -- --host patrol.example.co.id $owner_args --acme-email nope
status 2; says 'GAGAL.*--acme-email'; untouched

new_case "a weak --owner-password-file is refused and not repeated"
run -- --host patrol.example.co.id $owner_args --owner-password-file "$tmp/weak-pw"
status 2; says 'GAGAL.*--owner-password-file'; quiet 'weak'; untouched

new_case "an unreadable --owner-password-file"
run -- --host patrol.example.co.id $owner_args --owner-password-file "$tmp/missing"
status 2; says 'GAGAL.*--owner-password-file'; untouched

new_case "--smtp-port must be a port"
run -- --host patrol.example.co.id $owner_args --smtp-host smtp.example.co.id --smtp-port 99999
status 2; says 'GAGAL.*--smtp-port'; untouched

new_case "--smtp-host must be a host name"
run -- --host patrol.example.co.id $owner_args --smtp-host 'smtp example'
status 2; says 'GAGAL.*--smtp-host'; untouched

new_case "a secret given as a flag value is refused"
run -- --host patrol.example.co.id $owner_args --owner-password Owner-pass-2026
status 2; says 'KESALAHAN.*--owner-password'; quiet 'Owner-pass-2026'; untouched

new_case "a flag without its value"
run -- --host
status 2; says 'KESALAHAN.*--host'; untouched

# ── TAQ-37 Part 2 PR 3 (D-117): GHCR token flow ─────────────────────────────
# Non-interactive without a token is refused up front. `setsid` detaches the
# stubbed shell from the harness's controlling terminal so install.sh's
# /dev/tty open fails as it would in curl | sh.
new_case "non-interactive install without a GHCR token: refused up front"
if command -v setsid >/dev/null 2>&1; then
  rc=0
  # shellcheck disable=SC2046
  setsid -w env -i $(base_env) \
    sh -s -- --repo "$src" --dir "$root" --host patrol.example.co.id --owner-email owner@example.co.id \
    --offsite "$case_dir/offsite" < "$repo/install.sh" > "$out" 2>&1 || rc=$?
  status 2; says 'GAGAL.*--ghcr-token'; untouched
else
  echo "skip: $name (no setsid)"
fi

new_case "--ghcr-token-file and the GARDA_* variables work like the flags"
run GARDA_HOST=patrol.example.co.id GARDA_OWNER_EMAIL=owner@example.co.id GARDA_GHCR_TOKEN_FILE="$tmp/ghcr-token" \
  GARDA_OWNER_NAME=Budi -- --offsite "$case_dir/offsite"
status 0
grep -qx 'SERVER_HOST=patrol.example.co.id' "$(envfile)" || bad "GARDA_HOST not used"
grep -qx 'GHCR_TOKEN=file-pat' "$(envfile)" || bad "--ghcr-token-file not written to .env"
grep -q '"firstName":"Budi"' "$case_dir/owner.json" 2>/dev/null || bad "GARDA_OWNER_NAME not used"
quiet 'file-pat'

# ── fresh install ───────────────────────────────────────────────────────────
new_case "fresh install"
install_ok --smtp-host smtp.example.co.id --smtp-port 587 --smtp-user garda --smtp-from 'GARDA <noreply@example.co.id>' \
  --smtp-password-file "$tmp/smtp-pw"
status 0
called '^make preflight$'; called '^make up$'; not_called 'pg_dump'; not_called '^make certs'
# Let's Encrypt: staging dry run first, then the production order, before the stack starts.
called 'docker run .*certonly .*--dry-run'
dry=$(line_of 'certonly .*--dry-run'); order=$(line_of 'certonly .*--keep-until-expiring'); up=$(line_of '^make up$')
[ -n "$dry" ] && [ -n "$order" ] && [ "$dry" -lt "$order" ] && [ "$order" -lt "$up" ] || bad "expected dry run < order < make up (got $dry $order $up)"
called 'docker run .*--network host .*certonly .*--standalone'
openssl verify -CAfile "$tmp/acme-root.pem" "$root/infra/nginx/certs/cert.pem" >/dev/null 2>&1 || bad "nginx certificate is not from the ACME root"
cmp -s "$root/infra/nginx/certs/ca.pem" "$tmp/acme-root.pem" || bad "ca.pem is not the ACME root"
[ ! -e "$root/infra/nginx/certs/ca-key.pem" ] || bad "a private CA key was created"
called 'curl .*--connect-to ::127\.0\.0\.1: .*https://patrol\.example\.co\.id/ready'
says 'https://patrol\.example\.co\.id'; says 'Pengaturan terpandu'; quiet 'securepatrol-ca'; quiet 'KC_BOOTSTRAP'
[ -f "$(envfile)" ] || bad ".env missing"
grep -qx "OFFSITE_BACKUP_REPO=$case_dir/offsite" "$(envfile)" || bad "--offsite not written to .env"
grep -qx 'GHCR_TOKEN=test-pat' "$(envfile)" || bad "--ghcr-token not written to .env"
grep -qx 'ACME_EMAIL=owner@example.co.id' "$(envfile)" || bad "ACME_EMAIL does not default to the owner e-mail"
grep -qx 'GARDA_OWNER_EMAIL=owner@example.co.id' "$(envfile)" || bad "GARDA_OWNER_EMAIL not in .env"
grep -qx 'SMTP_HOST=smtp.example.co.id' "$(envfile)" || bad "--smtp-host not written"
grep -qx 'SMTP_PORT=587' "$(envfile)" || bad "--smtp-port not written"
grep -qx "SMTP_USER='garda'" "$(envfile)" || bad "--smtp-user not written (quoted)"
grep -qx "SMTP_FROM='GARDA <noreply@example.co.id>'" "$(envfile)" || bad "--smtp-from not written (quoted)"
grep -qx "SMTP_PASSWORD='smtp-s3cret-value'" "$(envfile)" || bad "--smtp-password-file not written (quoted)"
case $(ls -l "$(envfile)") in -rw-------*) ;; *) bad ".env is not mode 600" ;; esac
# The owner account: realm admin, temporary password from the 0600 file, JSON on stdin only.
called 'kcadm create users .*-r securepatrol-client1 -f -'
called 'add-roles .*-r securepatrol-client1 --uid u-1 --rolename admin'
[ -s "$(pwfile)" ] || bad "no owner password file"
case $(ls -l "$(pwfile)" 2>/dev/null) in -rw-------*) ;; *) bad "owner password file is not mode 600" ;; esac
pw=$(cat "$(pwfile)" 2>/dev/null)
[ "${#pw}" -ge 24 ] || bad "generated owner password is too short"
grep -qF "\"value\":\"$pw\"" "$case_dir/owner.json" 2>/dev/null || bad "account not created with the password from the file"
grep -q '"temporary":true' "$case_dir/owner.json" 2>/dev/null || bad "owner password is not temporary"
grep -q '"email":"owner@example.co.id"' "$case_dir/owner.json" 2>/dev/null || bad "owner e-mail not in the account"
grep -q '"firstName":"Pemilik"' "$case_dir/owner.json" 2>/dev/null || bad "owner name does not default to Pemilik"
! grep -qF -- "$pw" "$log" || bad "the owner password appears on a command line"
! grep -qF -- "$pw" "$out" || bad "the owner password was printed although stdout is not a terminal"
says 'owner@example\.co\.id'; says 'secrets/owner-password'
grep -E '(PASSWORD|SECRET|_KEY)=.{20,}' "$(envfile)" | cut -d= -f2- | tr -d "'" > "$case_dir/secrets"
[ "$(wc -l < "$case_dir/secrets")" -ge 10 ] || bad "expected generated secrets in .env"
! grep -qFf "$case_dir/secrets" "$out" || bad "a secret from .env was printed"
quiet 'smtp-s3cret-value'
fresh_case=$case_dir

# ── re-run: keeps everything ────────────────────────────────────────────────
name="re-run keeps secrets, certificate and owner, dumps the databases first"
root="$fresh_case/opt"; case_dir=$fresh_case; log="$fresh_case/calls"; out="$fresh_case/out"
cp "$(envfile)" "$fresh_case/env.before"
cp "$root/infra/nginx/certs/cert.pem" "$fresh_case/cert.before"
cp "$case_dir/owner.json" "$fresh_case/owner.before"
: > "$log"
run STUB_RUNNING=1 STUB_VOLUMES=infra_pgdata STUB_STACK_DIR="$root/infra" -- --offsite /srv/elsewhere --owner-email other@example.co.id
status 0
not_called 'certonly'; not_called 'create users'; called 'pg_dump'; called '^make up$'
called 'add-roles .*--rolename admin'
ls "$root"/infra/backups/*-install-rerun/securepatrol.dump >/dev/null 2>&1 || bad "no install-rerun dump"
cmp -s "$(envfile)" "$fresh_case/env.before" || bad ".env changed"
cmp -s "$root/infra/nginx/certs/cert.pem" "$fresh_case/cert.before" || bad "certificate changed"
cmp -s "$case_dir/owner.json" "$fresh_case/owner.before" || bad "owner account changed"
[ -s "$(pwfile)" ] || bad "owner password file removed while the password is still temporary"
says 'PERINGATAN.*--offsite'; says 'PERINGATAN.*--owner-email'; says 'dipakai lagi'

name="re-run with a different --host"
: > "$log"
run -- --host other.example.co.id
status 2; says 'GAGAL.*patrol\.example\.co\.id'; not_called '^make'
cmp -s "$(envfile)" "$fresh_case/env.before" || bad ".env changed"

name="re-run with --ghcr-token is warned and ignored (D-117)"
: > "$log"
run STUB_RUNNING=1 STUB_STACK_DIR="$root/infra" -- --ghcr-token rotated-pat-should-not-stick
status 0; says 'PERINGATAN.*--ghcr-token'
grep -qx 'GHCR_TOKEN=test-pat' "$(envfile)" || bad "re-run with --ghcr-token rewrote the token (must go through the web UI)"

name="a failed pre-update dump stops the run"
: > "$log"
run STUB_RUNNING=1 STUB_STACK_DIR="$root/infra" STUB_DUMP_FAIL=1 --
status 1; not_called '^make up$'

name="once the owner has set their own password the file is deleted"
: > "$log"
run STUB_RUNNING=1 STUB_STACK_DIR="$root/infra" STUB_OWNER_DONE=1 --
status 0; not_called 'create users'
[ ! -e "$(pwfile)" ] || bad "owner password file kept after the owner set their own password"
says 'sudah diganti'

# ── Let's Encrypt ───────────────────────────────────────────────────────────
new_case "Let's Encrypt fails: stop before the stack, exit 1; the same command resumes"
run STUB_ACME_FAIL=1 -- --host patrol.example.co.id $owner_args --offsite "$case_dir/offsite"
status 1; says "Let's Encrypt"; says 'port 80'; says 'record A'; says 'perintah yang sama'
not_called '^make up$'; not_called 'certonly .*--keep-until-expiring'
[ -f "$(envfile)" ] || bad ".env not kept"
[ ! -e "$root/infra/nginx/certs/cert.pem" ] || bad "a certificate was installed"
cp "$(envfile)" "$case_dir/env.first"
: > "$log"
run -- --host patrol.example.co.id $owner_args --offsite "$case_dir/offsite"
status 0; called 'certonly .*--dry-run'; called 'certonly .*--keep-until-expiring'; called '^make up$'
cmp -s "$(envfile)" "$case_dir/env.first" || bad ".env changed"

new_case "a certificate valid for 30 days or less is ordered again"
run STUB_CERT_DAYS=20 -- --host patrol.example.co.id $owner_args --offsite "$case_dir/offsite"
status 0
first=$(cert_serial)
: > "$log"
run --
status 0; called 'certonly .*--keep-until-expiring'
[ "$(cert_serial)" != "$first" ] || bad "certificate was not replaced"

new_case "a certificate from another CA (old private CA) is replaced"
install_ok
status 0
printf '[req]\ndistinguished_name=dn\nprompt=no\n[dn]\nCN=patrol.example.co.id\n[ext]\nsubjectAltName=DNS:patrol.example.co.id\n' > "$case_dir/self.cnf"
openssl req -x509 -new -nodes -newkey rsa:2048 -days 365 -config "$case_dir/self.cnf" -extensions ext \
  -keyout "$root/infra/nginx/certs/key.pem" -out "$root/infra/nginx/certs/cert.pem" 2>/dev/null
: > "$log"
run --
status 0; called 'certonly .*--keep-until-expiring'
openssl verify -CAfile "$tmp/acme-root.pem" "$root/infra/nginx/certs/cert.pem" >/dev/null 2>&1 || bad "not replaced by the ACME certificate"

new_case "a supplied --owner-password-file is the temporary password"
install_ok --owner-password-file "$tmp/owner-pw"
status 0
grep -qF '"value":"Owner-pass-2026"' "$case_dir/owner.json" 2>/dev/null || bad "supplied password not used"
[ "$(cat "$(pwfile)")" = Owner-pass-2026 ] || bad "supplied password not kept in secrets/owner-password"
quiet 'Owner-pass-2026'

# ── failures explain themselves ─────────────────────────────────────────────
new_case "make up fails"
run STUB_MAKE_FAIL=up -- --host patrol.example.co.id $owner_args --offsite "$case_dir/offsite"
status 1; says 'boom from up'; says 'GAGAL di langkah.*menyalakan stack'; says 'aman dijalankan ulang'; says 'docker compose ps'
quiet 'GARDA berjalan'; not_called 'create users'

new_case "stack starts but does not answer: the URL, the unhealthy services and their logs"
run STUB_HEALTH=no -- --host patrol.example.co.id $owner_args --offsite "$case_dir/offsite"
status 1; says 'GAGAL di langkah.*kesehatan'; says 'tidak menjawab: https://patrol\.example\.co\.id/health'
called 'docker compose ps -a --format'; quiet 'GARDA berjalan'; not_called 'create users'

# A default ACL on a parent directory makes the kernel ignore umask (the CI
# runner's /opt has one): new files holding secrets must still end up 600.
new_case ".env stays 600 under a default ACL"
if command -v setfacl >/dev/null 2>&1; then
  setfacl -d -m u::rwx,g::rwx,o::rwx "$case_dir"
  install_ok
  status 0
  case $(ls -l "$(envfile)") in -rw-------*) ;; *) bad ".env is not mode 600" ;; esac
  case $(ls -l "$(pwfile)") in -rw-------*) ;; *) bad "owner password file is not mode 600" ;; esac
else
  echo "skip: $name (no setfacl)"
fi

# ── bare server ─────────────────────────────────────────────────────────────
new_case "no Docker: installed from Docker's apt repository"
rm "$case_dir/bin/docker"
install_ok
status 0
called '^apt-get .*install .*docker-ce docker-ce-cli containerd\.io docker-buildx-plugin docker-compose-plugin'
called 'curl .*download\.docker\.com/linux/ubuntu/gpg'
called '^systemctl enable --now docker'

new_case "Docker removed but its volumes remain: still no new secrets"
rm "$case_dir/bin/docker"
run STUB_VOLUMES=infra_pgdata -- --host patrol.example.co.id $owner_args
status 1; says 'infra_pgdata'; says 'pulihkan'; not_called '^make'; [ ! -e "$(envfile)" ] || bad ".env created"

# ── review of PR #107 ───────────────────────────────────────────────────────
for h in patrol.example.co.id. a..b -bad 999.1.1.1 'under_score.example.co.id'; do
  new_case "bad --host $h is refused before anything changes"
  run -- --host "$h"
  status 2; says 'GAGAL.*--host'; untouched
done
for h in patrol.example.co.id sub.patrol.example.co.id; do
  new_case "good --host $h"
  run -- --host "$h" --check
  status 0
done

new_case "lost .env without a checkout: the advice works"
run STUB_VOLUMES=infra_pgdata -- --host patrol.example.co.id
status 2; says "pulihkan .*$root/infra/.env"
mkdir -p "$root/infra"
cp "$fresh_case/env.before" "$root/infra/.env"
run STUB_VOLUMES=infra_pgdata -- --offsite "$case_dir/offsite"
status 0; called '^make up$'
cmp -s "$(envfile)" "$fresh_case/env.before" || bad "restored .env changed"
[ -f "$root/infra/Makefile" ] || bad "source not cloned around the restored .env"

foreign() { mkdir -p "$1/infra" && printf 'env up:\n\t@echo FOREIGN\n' > "$1/infra/Makefile"; }
new_case "another project's infra/Makefile is not run"
foreign "$root"
run -- --host patrol.example.co.id
status 2; says 'GAGAL.*bukan checkout GARDA'; not_called '^make'

new_case "an unrelated compose project named infra"
foreign "$case_dir/other"
run STUB_STACK_DIR="$case_dir/other/infra" -- --host patrol.example.co.id
status 2; says 'GAGAL.*bukan GARDA'; quiet 'dengan --dir'; untouched

new_case "a GARDA stack from another directory: told to use it"
run STUB_STACK_DIR="$fresh_case/opt/infra" -- --host patrol.example.co.id
status 2; says "dengan --dir $fresh_case/opt"

leftovers() { for f in "$root" "$root".partial.*; do [ ! -e "$f" ] || bad "left behind: $f"; done; }
new_case "--ref installs that commit; re-running the same command is fine"
install_ok_ref() { install_ok --ref "$old_ref"; }
install_ok_ref
status 0; quiet 'PERINGATAN.*--ref'
[ "$(git -C "$root" rev-parse HEAD)" = "$old_ref" ] || bad "wrong commit checked out"
install_ok_ref
status 0
: > "$log"
run -- --ref "$(git -C "$src" rev-parse HEAD)"
status 2; says 'GAGAL.*--ref'; not_called '^make'
run -- --repo /nowhere
status 2; says 'GAGAL.*--repo'; not_called '^make'

new_case "no --ref: says the tip of the branch is installed"
install_ok
status 0; says 'PERINGATAN.*--ref'

new_case "unknown --ref leaves nothing behind"
run -- --host patrol.example.co.id $owner_args --ref does-not-exist
status 1; says 'GAGAL di langkah.*kode sumber'; leftovers; not_called '^make'

new_case "failed clone leaves nothing behind"
run -- --host patrol.example.co.id $owner_args --repo /nowhere
status 1; says 'GAGAL di langkah.*kode sumber'; leftovers
quiet 'docker compose ps'

new_case "credentials in --repo are refused and not repeated"
run -- --host patrol.example.co.id --repo https://me:s3cr3t-token@example.com/r.git
status 2; says 'kredensial'; quiet 's3cr3t'; untouched

new_case "snap Docker"
run STUB_DOCKER_ROOT=/var/snap/docker/common/var-lib-docker -- --host patrol.example.co.id
status 2; says 'GAGAL.*snap'; untouched

new_case "no buildx"
run STUB_BUILDX=no -- --host patrol.example.co.id
status 2; says 'GAGAL.*buildx'; untouched

new_case "stack subnet clashes with a route"
run STUB_ROUTES=default,172.28.0.0/16 -- --host patrol.example.co.id
status 2; says 'GAGAL.*172\.28\.0\.0/24.*--subnet'; untouched
run STUB_ROUTES=default,172.28.0.0/16 -- --host patrol.example.co.id $owner_args --offsite "$case_dir/offsite" --subnet 10.231.7.0/24
status 0
grep -qx 'SP_DOCKER_SUBNET=10.231.7.0/24' "$(envfile)" || bad "--subnet not written to .env"

new_case "our own bridge is not a clash"
run STUB_ROUTES=172.28.0.0/24 STUB_RUNNING=1 -- --host patrol.example.co.id --check
status 0

new_case "a network left by a half-failed run is not a clash"
run STUB_ROUTES=172.28.0.0/24 STUB_NETWORK=1 -- --host patrol.example.co.id --check
status 0

new_case "download.docker.com unreachable on a bare server"
rm "$case_dir/bin/docker"
run STUB_UNREACHABLE=download.docker.com -- --host patrol.example.co.id
status 2; says 'GAGAL.*download\.docker\.com'; untouched

new_case "repository unreachable"
run STUB_UNREACHABLE=github.com -- --host patrol.example.co.id --repo https://github.com/x/y.git
status 2; says 'GAGAL.*github\.com'; untouched

new_case "an unreachable image registry only warns"
run STUB_UNREACHABLE=quay.io -- --host patrol.example.co.id --check
status 0; says 'PERINGATAN.*quay\.io'

new_case "failed apt step removes the apt source it added"
rm "$case_dir/bin/docker"
run STUB_APT_FAIL=1 -- --host patrol.example.co.id $owner_args
status 1; says 'GAGAL di langkah.*Docker'; quiet 'docker compose ps'
[ ! -e "$case_dir/apt/sources.list.d/docker.list" ] || bad "docker.list left behind"

new_case "no command can read the rest of a piped script"
install_ok
: > "$log"
# shellcheck disable=SC2046
echo LEFTOVER | env -i $(base_env) sh "$root/install.sh" > "$out" 2>&1 || bad "run from the checkout failed"
called '^make up$'; not_called 'stdin leaked'

new_case "a restrictive umask does not make the source unreadable"
saved=$(umask); umask 077
install_ok
umask "$saved"
status 0
case $(ls -l "$root/infra/Makefile") in -rw-r--r--*) ;; *) bad "cloned files are not world-readable" ;; esac

new_case "a truncated download runs nothing"
size=$(wc -c < "$repo/install.sh")
cut=2
while [ "$cut" -le 60 ]; do
  head -c "$((size - cut))" "$repo/install.sh" \
    | env -i PATH="$case_dir/bin:$tools" STUB_LOG="$log" GARDA_OS_RELEASE="$tmp/ubuntu" GARDA_MEMINFO="$tmp/mem16g" \
      sh -s -- --check --host patrol.example.co.id --dir "$root" > "$out" 2>&1 || true
  ! grep -q 'memeriksa server' "$out" || { bad "ran with the last $cut bytes missing"; break; }
  cut=$((cut + 1))
done

new_case "re-run dumps never push out other database dumps"
mkdir -p "$case_dir/infra/backups"
cp -R "$repo/infra/scripts" "$case_dir/infra/"
cp "$fresh_case/env.before" "$case_dir/infra/.env"
i=10
while [ "$i" -le 19 ]; do mkdir "$case_dir/infra/backups/202601${i}T000000Z-pre-v1.0.$i"; i=$((i + 1)); done
dump() { env -i PATH="$case_dir/bin:$tools" STUB_LOG="$log" sh "$case_dir/infra/scripts/backup-db.sh" "$1" > "$out" 2>&1 || bad "backup-db $1 failed"; }
count() { ls -d "$case_dir"/infra/backups/*"$1"* 2>/dev/null | wc -l | tr -d ' '; }
dump install-rerun
[ "$(count -pre-v)" = 10 ] || bad "a re-run dump removed a pre-deploy dump"
dump manual
[ "$(count -install-rerun)" = 1 ] || bad "another dump removed the re-run dump"
[ "$(count Z-)" = 11 ] || bad "other labels are no longer limited to 10: $(count Z-)"

# ── drift: the renewal timer runs the ACME renewal (D-197) ──────────────────
# The real install is exercised by ci-installer.yml (useradd is absent from the
# stubbed harness, so install_certs_renew short-circuits). Here: confirm the
# units exist, renew through acme.sh, and install.sh wires them into the flow.
new_case "certs-renew systemd units run acme.sh renew and are wired"
: > "$out"
[ -f "$repo/infra/systemd/garda-certs-renew.service" ] || bad "garda-certs-renew.service missing"
[ -f "$repo/infra/systemd/garda-certs-renew.timer" ] || bad "garda-certs-renew.timer missing"
grep -q '^ExecStart=.*infra/scripts/acme.sh renew$' "$repo/infra/systemd/garda-certs-renew.service" || bad "renewal does not run acme.sh renew"
grep -q 'RandomizedDelaySec=4h' "$repo/infra/systemd/garda-certs-renew.timer" || bad "timer lacks RandomizedDelaySec=4h"
grep -qE '^install_certs_renew\(\)' "$repo/install.sh" || bad "install.sh does not define install_certs_renew"
grep -qE 'step .*install_certs_renew' "$repo/install.sh" || bad "install.sh does not call install_certs_renew from the flow"

# ── drift: no private-CA path in the product (D-197 supersedes D-125) ───────
new_case "the private CA is gone from the product"
: > "$out"
for f in certs.sh certs-renew-if-due.sh certs-restore-previous.sh; do
  [ ! -e "$repo/infra/scripts/$f" ] || bad "infra/scripts/$f still exists"
done
! grep -nE 'make certs|(^|[^-])certs\.sh|securepatrol-ca' "$repo/install.sh" "$repo/infra/Makefile" "$repo/infra/scripts/preflight.sh" \
  "$repo/infra/scripts/gen-env.sh" "$repo/infra/scripts/acme.sh" > "$out" || bad "private-CA references left"

# ── drift: the port list follows the compose files ──────────────────────────
new_case "every published port is checked"
: > "$out"
published=$(sed -n 's/^ *- "\([0-9.]*:\)\{0,1\}\([0-9][0-9]*\):[0-9][0-9]*".*/\2/p' \
  "$repo/infra/docker-compose.yml" "$repo/infra/docker-compose.app.yml" "$repo/infra/docker-compose.ops.yml" | sort -u)
[ -n "$published" ] || bad "no ports found in the compose files"
listed=" $(grep -E '^(PUBLIC|LOCAL)_PORTS=' "$repo/install.sh" 2>/dev/null | cut -d'"' -f2 | tr '\n' ' ') "
for p in $published; do
  case $listed in *" $p "*) ;; *) bad "port $p is published but not in install.sh" ;; esac
done

echo
[ "$fails" = 0 ] || { echo "test-install: $fails failure(s)"; exit 1; }
echo "test-install: all $n cases passed"
