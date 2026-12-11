#!/bin/sh
# Encode D-128 / TAQ-10 structurally (pstack:principle-encode-lessons-in-structure):
#   * nginx upstreams are a closed allowlist (api_backend, web_frontend,
#     keycloak_backend, minio_backend);
#   * no proxy_pass may target an upstream outside that set, a unix socket,
#     or any path under /srv/garda-agent/* or /var/lib/garda-host-agent/*;
#   * no root or alias directive may reach those host-agent paths either.
# The host-agent is privileged (D-114) and reached only via bind-mounted files
# (D-120); nginx must have no route to it. This script IS the gate: CI runs it
# on infra/nginx/nginx.conf (must pass) and on a synthetic bad fixture (must
# fail) in ci-infra.yml's validate-nginx job.
#
# usage: check-nginx-upstreams.sh <nginx.conf> [...]
set -eu

ALLOWED='api_backend web_frontend keycloak_backend minio_backend'

usage() {
    echo "usage: $0 <nginx.conf> [...]" >&2
    exit 2
}

[ $# -ge 1 ] || usage

fail=0
report() {
    echo "$1" >&2
    fail=1
}

for f in "$@"; do
    if [ ! -f "$f" ]; then
        report "$0: missing $f"
        continue
    fi

    # 1) `upstream <name>` blocks must be in the allowlist.
    while IFS=: read -r line body; do
        [ -n "${line:-}" ] || continue
        name=$(printf '%s' "$body" | sed -n 's/^[[:space:]]*upstream[[:space:]]\{1,\}\([A-Za-z0-9_]\{1,\}\).*/\1/p')
        [ -n "$name" ] || continue
        case " $ALLOWED " in
            *" $name "*) ;;
            *) report "$f:$line: upstream '$name' is not in the allowlist ($ALLOWED)" ;;
        esac
    done <<EOF
$(grep -nE '^[[:space:]]*upstream[[:space:]]+[A-Za-z0-9_]+' "$f" || true)
EOF

    # 2) `proxy_pass http(s)://<target>` — the <target> must be in the allowlist.
    while IFS=: read -r line body; do
        [ -n "${line:-}" ] || continue
        target=$(printf '%s' "$body" | sed -n 's|.*proxy_pass[[:space:]]\{1,\}https\{0,1\}://\([^/;[:space:]]\{1,\}\).*|\1|p')
        [ -n "$target" ] || continue
        host=${target%%:*}
        case " $ALLOWED " in
            *" $host "*) ;;
            *) report "$f:$line: proxy_pass target '$host' is not in the allowlist ($ALLOWED)" ;;
        esac
    done <<EOF
$(grep -nE 'proxy_pass[[:space:]]+https?://' "$f" || true)
EOF

    # 3) `proxy_pass unix:...` — always refused (host-agent socket, D-114).
    while IFS=: read -r line _; do
        [ -n "${line:-}" ] || continue
        report "$f:$line: proxy_pass to a unix socket is forbidden (D-114)"
    done <<EOF
$(grep -nE 'proxy_pass[[:space:]]+(https?://)?unix:' "$f" || true)
EOF

    # 4) Any proxy_pass, root, or alias that reaches the host-agent file layout
    #    (D-120) is refused, even if it looks like it targets an allowed upstream.
    while IFS=: read -r line _; do
        [ -n "${line:-}" ] || continue
        report "$f:$line: directive reaches the host-agent path (/srv/garda-agent or /var/lib/garda-host-agent) — D-114/D-120 forbids"
    done <<EOF
$(grep -nE '(^|[[:space:]])(proxy_pass|root|alias)[[:space:]]+[^;]*(/srv/garda-agent|/var/lib/garda-host-agent)' "$f" || true)
EOF
done

exit $fail
