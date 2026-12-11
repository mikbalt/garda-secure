#!/bin/sh
# Tests for ../scripts/certs-renew-if-due.sh (TAQ-10 PR 3, D-130). Real openssl
# against two real leaf fixtures (one expiring in 20 days, one in 60 days) —
# the expiry check is never mocked. make and docker are stubbed so the test
# does not need a stack.
#   sh infra/scripts/test-certs-renew-if-due.sh
set -eu
repo=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
tmp=$(mktemp -d)
tmp=$(CDPATH='' cd -- "$tmp" && pwd -P)
trap 'rm -rf "$tmp"' EXIT

command -v openssl >/dev/null || { echo "openssl is required"; exit 1; }

# A fresh INFRA_DIR per case: real scripts, stubbed make + docker, a fixture
# cert of the requested lifetime at nginx/certs/cert.pem.
setup() { # days_valid
  rm -rf "$tmp/infra"
  mkdir -p "$tmp/infra/scripts" "$tmp/infra/nginx/certs" "$tmp/bin"
  cp "$repo/infra/scripts/lib.sh" "$tmp/infra/scripts/"
  cp "$repo/infra/scripts/certs-renew-if-due.sh" "$tmp/infra/scripts/"
  # //CN=test: the double slash stops MSYS on Git Bash (Windows) from rewriting
  # the -subj argument as a path; OpenSSL collapses it to /CN=test either way.
  openssl req -x509 -newkey rsa:2048 -nodes -days "$1" \
    -subj //CN=test -keyout "$tmp/infra/nginx/certs/key.pem" \
    -out "$tmp/infra/nginx/certs/cert.pem" 2>/dev/null
  : > "$tmp/calls"
  # Stub make: log the first non-flag arg and the last arg (the target), so
  # `make -C $INFRA_DIR certs-renew` lands as `make certs-renew`.
  cat > "$tmp/bin/make" <<'EOF'
#!/bin/sh
for a in "$@"; do last=$a; done
echo "make $last" >> "$CALLS"
EOF
  cat > "$tmp/bin/docker" <<'EOF'
#!/bin/sh
echo "docker $*" >> "$CALLS"
EOF
  chmod +x "$tmp/bin/make" "$tmp/bin/docker"
}

run() {
  rc=0
  PATH="$tmp/bin:$PATH" CALLS="$tmp/calls" \
    sh "$tmp/infra/scripts/certs-renew-if-due.sh" > "$tmp/out" 2>&1 || rc=$?
}

fails=0
bad() { echo "FAIL: $1"; sed 's/^/     | /' "$tmp/out"; echo "calls:"; sed 's/^/     > /' "$tmp/calls"; fails=$((fails + 1)); }

# ── cert valid for 60 days: idempotent no-op ────────────────────────────────
setup 60
run
[ "$rc" = 0 ] || bad ">=30 d case: wrapper exited $rc"
[ ! -s "$tmp/calls" ] || bad ">=30 d case: wrapper called make or docker"
[ ! -s "$tmp/out" ] || bad ">=30 d case: wrapper printed something"

# ── cert expiring in 20 days: rotate + reload ───────────────────────────────
setup 20
run
[ "$rc" = 0 ] || bad "<30 d case: wrapper exited $rc"
grep -q '^make certs-renew$' "$tmp/calls" || bad "<30 d case: make certs-renew not called"
grep -q 'docker .*compose exec .*nginx .*nginx -s reload' "$tmp/calls" || bad "<30 d case: nginx reload not called"
# Fail-closed ordering: reload must come after rotation.
make_line=$(grep -n '^make certs-renew$' "$tmp/calls" | head -1 | cut -d: -f1)
reload_line=$(grep -n 'nginx -s reload' "$tmp/calls" | head -1 | cut -d: -f1)
[ "$make_line" -lt "$reload_line" ] || bad "<30 d case: reload ran before rotation"

# ── no cert on disk: actionable failure ─────────────────────────────────────
setup 60
rm "$tmp/infra/nginx/certs/cert.pem"
run
[ "$rc" != 0 ] || bad "missing cert: wrapper exited 0 (expected failure)"
grep -qi 'no leaf' "$tmp/out" || bad "missing cert: wrapper did not say so"

echo
[ "$fails" = 0 ] || { echo "test-certs-renew-if-due: $fails failure(s)"; exit 1; }
echo "test-certs-renew-if-due: all cases passed"
