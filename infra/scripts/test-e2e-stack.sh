#!/bin/sh
# Checks of ci-e2e-stack.yml against the stack booted by `make up`, one phase
# per workflow step (each step is its own shell, so the helpers live here):
#   sh scripts/test-e2e-stack.sh <phase>          (from infra/)
# Needs REALM, CACERT, BASE and RUNNER_TEMP from the job env, and DEVICE_PW
# (written to GITHUB_ENV by the seed phase) for the later phases.
set -eu
. "$(dirname -- "$0")/lib.sh"
cd "$INFRA_DIR"
[ $# -eq 1 ] || die "usage: $0 <phase>"
# setup writes .env; every other phase reads it.
[ "$1" = setup ] || load_env "$INFRA_DIR/.env"

# psql_as USER PASSWORD [psql args] — over TCP, so the role's password and grants apply.
psql_as() {
  _pu=$1 _pp=$2; shift 2
  docker compose exec -T -e PGPASSWORD="$_pp" postgres psql -v ON_ERROR_STOP=1 -h 127.0.0.1 -U "$_pu" -d "$POSTGRES_DB" -qAt "$@"
}
sql() { psql_as "$POSTGRES_USER" "$POSTGRES_PASSWORD" -c "$1"; }
kc() { docker compose exec -T keycloak /opt/keycloak/bin/kcadm.sh "$@" --config /tmp/ci.config; }

phase_setup() {
  sh scripts/gen-env.sh localhost
  mkdir -p "$RUNNER_TEMP/offsite"
  sed -i "s|^OFFSITE_BACKUP_REPO=.*|OFFSITE_BACKUP_REPO=$RUNNER_TEMP/offsite|" .env
  make certs
  make preflight
}

phase_offsite_image() {
  image=$(docker compose config --images | grep '/backup-offsite:')
  docker run --rm -v "$PWD/backup-offsite/licenses:/want:ro" --entrypoint sh "$image" -euc '
    cd /usr/share/licenses
    cmp NOTICE /want/NOTICE
    cmp restic/LICENSE /want/restic/LICENSE
    grep -q "Nick Craig-Wood" rclone/github.com/rclone/rclone/COPYING
    test -s go/LICENSE
    grep -q "^restic " versions.txt
    grep -qE "^rclone v[0-9]+\.[0-9]+\.[0-9]+$" versions.txt   # an upstream tag
    grep -q "^busybox .*GPL" alpine-packages.txt
    for tool in restic rclone; do
      while read -r module version; do
        test -n "$(find "$tool/$module" -type f | head -n 1)" || { echo "no licence for $module $version ($tool)" >&2; exit 1; }
      done < "$tool/modules.txt"
      echo "$tool: $(wc -l < "$tool/modules.txt") linked modules"
    done
    # NOTICE names the MPL modules: it must name every one that ships.
    for f in $(grep -rl "^Mozilla Public License" restic rclone); do
      module=${f#*/}; module=${module%/*}
      grep -qF "$module" NOTICE || { echo "MPL module not in NOTICE: $module" >&2; exit 1; }
    done
    cat versions.txt
    left=$(find / -xdev \( -name mc -o -name mcli \) -type f -o -xdev \( -name mc -o -name mcli \) -type l)
    test -z "$left" || { echo "mc is still in the image: $left" >&2; exit 1; }'
}

phase_gpl_report() {
  for image in $(docker compose config --images | grep -E '/(api|web|backup-offsite):' | sort -u); do
    echo "== $image"
    docker run --rm --entrypoint cat "$image" /lib/apk/db/installed \
      | awk -F: '$1=="P"{p=$2} $1=="L" && /GPL/{print p": "substr($0,3)}'
  done
}

phase_signer_chain() {
  site=$(psql_as sp_runtime "$SP_RUNTIME_DB_PASSWORD" -c "insert into sites (name, keycloak_realm) values ('ci chain','ci') returning id" | head -1)
  guard=$(psql_as sp_runtime "$SP_RUNTIME_DB_PASSWORD" -c "insert into guards (name, role, site_id) values ('G','guard','$site') returning id" | head -1)
  inc=$(psql_as sp_runtime "$SP_RUNTIME_DB_PASSWORD" -c "insert into incidents (site_id, guard_id, type, severity, occurred_at) values ('$site','$guard','theft','low',now()) returning id" | head -1)
  psql_as sp_runtime "$SP_RUNTIME_DB_PASSWORD" -c "select chain_append('incident','$inc')" >/dev/null
  docker compose exec -T signer wget -qO- --post-data= "http://127.0.0.1:9092/sign?site_id=$site"
  docker compose exec -T signer /app/signer verify --site "$site"
  # The owner wipes signed_heads, rewrites the past and re-chains: the signer must still refuse.
  psql_as "$APP_DB_USER" "$APP_DB_PASSWORD" <<SQL
alter table signed_heads disable trigger user;
delete from signed_heads where site_id = '$site';
alter table signed_heads enable trigger user;
alter table record_chain disable trigger user;
alter table record_chain_heads disable trigger user;
update incidents set description = 'nothing happened' where id = '$inc';
delete from record_chain where site_id = '$site';
delete from record_chain_heads where site_id = '$site';
select chain_append('incident', '$inc');
alter table record_chain enable trigger user;
alter table record_chain_heads enable trigger user;
SQL
  if docker compose exec -T signer wget -qO- --post-data= "http://127.0.0.1:9092/sign?site_id=$site"; then
    echo "signer re-signed a rewritten past after signed_heads was wiped" >&2; exit 1
  fi
  if docker compose exec -T signer /app/signer verify --site "$site"; then
    echo "verify accepted a rewritten past" >&2; exit 1
  fi
  if psql_as sp_runtime "$SP_RUNTIME_DB_PASSWORD" -c "alter table record_chain disable trigger user" 2>/dev/null; then
    echo "runtime role can disable chain triggers" >&2; exit 1
  fi
}

phase_keycloak_ports() {
  docker compose exec -T keycloak /opt/keycloak/bin/kc.sh --version | tee /dev/stderr | grep -q '^Keycloak 26\.'
  # /health and /metrics are not served on the main port (8080, host 127.0.0.1:8081) ...
  test "$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8081/auth/health/ready)" = 404
  test "$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8081/auth/metrics)" = 404
  # ... but on 9000 inside the network, and 9000 is not published on the host.
  docker compose exec -T keycloak sh -c 'exec 3<>/dev/tcp/127.0.0.1/9000 && printf "GET /auth/health/ready HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n" >&3 && cat <&3' \
    | grep -q '"status": *"UP"'
  # `docker compose port` exits 0 (printing ":0") for unpublished ports;
  # `docker port` fails when nothing is published for 9000.
  if docker port "$(docker compose ps -q keycloak)" 9000 >/dev/null 2>&1; then
    echo "management port 9000 is published" >&2; exit 1
  fi
}

phase_seed() {
  echo "DEVICE_PW=Ci$(openssl rand -hex 12)A1" >> "$GITHUB_ENV"
  kc_login /tmp/ci.config
}

phase_device_user() {
  # Like the API's device accounts (D-041): a complete profile, else
  # VERIFY_PROFILE makes the password grant fail.
  kc create users -r "$REALM" -s username=tablet-ci -s enabled=true -s firstName=CI -s lastName=Tablet \
    -s email=tablet-ci@device.invalid -s emailVerified=true
  printf '%s\n' "$DEVICE_PW" | docker compose exec -T keycloak sh -c \
    'read -r pw; /opt/keycloak/bin/kcadm.sh set-password --config /tmp/ci.config -r "$1" --username tablet-ci --new-password "$pw"' sh "$REALM"
  kc add-roles -r "$REALM" --uusername tablet-ci --rolename device
  # keycloak-config.sh results
  kc get "realms/$REALM" --fields browserFlow | jq -e '.browserFlow == "browser-mfa"'
  kc get clients -r "$REALM" -q clientId=securepatrol-web --fields redirectUris \
    | jq -e '.[0].redirectUris == ["https://localhost/*"]'
  kc get roles/admin/composites -r "$REALM" | jq -e 'any(.[]; .name == "mfa-required")'
  for c in securepatrol-web securepatrol-tablet securepatrol-admin-api; do
    kc get clients -r "$REALM" -q "clientId=$c" --fields fullScopeAllowed | jq -e '.[0].fullScopeAllowed == false'
  done
  tid=$(kc get clients -r "$REALM" -q clientId=securepatrol-tablet --fields id | jq -r '.[0].id')
  kc get "clients/$tid/default-client-scopes" -r "$REALM" | jq -e 'any(.[]; .name == "basic")'
}

phase_public() {
  set -x
  curl -fsS --cacert "$CACERT" "$BASE/health"
  curl -fsS --cacert "$CACERT" "$BASE/ready"
  curl -fsS --cacert "$CACERT" "$BASE/" | grep -qi '<div id="root">'
  curl -fsS --cacert "$CACERT" "$BASE/config.js" | grep -q "$REALM"
  curl -fsS --cacert "$CACERT" "$BASE/auth/realms/$REALM/.well-known/openid-configuration" \
    | jq -e --arg iss "$BASE/auth/realms/$REALM" '.issuer == $iss'
  # Security headers on the app (INF-N4 / WEB-2)
  h=$(curl -fsS -o /dev/null -D - --cacert "$CACERT" "$BASE/")
  for name in Content-Security-Policy Strict-Transport-Security X-Content-Type-Options X-Frame-Options Referrer-Policy Permissions-Policy; do
    test "$(echo "$h" | grep -ci "^$name:")" = 1 || { echo "want exactly one $name" >&2; exit 1; }
  done
  # The edge serves the SPA CSP of web/nginx-security-headers.conf (TAQ-111).
  want=$(sed -n 's/^add_header Content-Security-Policy "\(.*\)" always;$/\1/p' ../web/nginx-security-headers.conf \
    | sed "s|\$host|${BASE#https://}|")
  got=$(echo "$h" | tr -d '\r' | sed -n 's/^[Cc]ontent-[Ss]ecurity-[Pp]olicy: //p')
  [ -n "$want" ] && [ "$got" = "$want" ] || { echo "CSP differs from web/nginx-security-headers.conf" >&2; exit 1; }
  # server_tokens off: no version number
  echo "$h" | tr -d '\r' | grep -qix 'server: nginx'
}

phase_token() {
  token=$(curl -fsS --cacert "$CACERT" \
    -d grant_type=password -d client_id=securepatrol-tablet -d username=tablet-ci \
    --data-urlencode "password=$DEVICE_PW" -d scope=openid \
    "$BASE/auth/realms/$REALM/protocol/openid-connect/token" | jq -er .access_token)
  echo "::add-mask::$token"
  curl -fsS --cacert "$CACERT" -H "Authorization: Bearer $token" "$BASE/api/v1/me" \
    | jq -e '.roles | index("device")'
  code=$(curl -sS -o /tmp/register.json -w '%{http_code}' --cacert "$CACERT" \
    -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
    -d '{"name":"ci-tablet"}' "$BASE/api/v1/device/register")
  cat /tmp/register.json
  case "$code" in 200|201) ;; *) echo "register returned $code" >&2; exit 1 ;; esac
  # No token -> 401
  test "$(curl -s -o /dev/null -w '%{http_code}' --cacert "$CACERT" "$BASE/api/v1/me")" = 401
}

phase_payroll() {
  site=$(sql "
    with c as (insert into client_orgs (id, name) values (gen_random_uuid(), 'ci payroll') returning id),
    s as (insert into sites (name, keycloak_realm, client_org_id) select 'ci payroll', '$REALM', id from c returning id),
    r as (insert into payroll_rules (id, client_id, rule_kind, params, valid_from, created_by)
          select gen_random_uuid(), id, 'shift_allowance', '{\"amount_rupiah\":25000,\"applies_to\":\"every_shift\"}', '2026-01-01', 'ci' from c),
    g as (insert into guards (name, role, site_id, employee_id) select n, 'guard', s.id, n from s, (values ('0017'), ('0018')) v(n) returning id, site_id),
    h as (insert into shifts (guard_id, site_id, start_time, end_time)
          select id, site_id, '2026-02-02 01:00Z', '2026-02-02 09:00Z' from g returning id, guard_id, site_id, start_time, end_time),
    a as (insert into attendance_records (shift_id, guard_id, site_id, status, clock_in_at, clock_out_at)
          select id, guard_id, site_id, 'present', start_time, end_time from h)
    select id from s")

  # An admin logs in with OTP in the browser; CI takes the token by password grant, allowed for this step only.
  pw="Ci$(openssl rand -hex 12)A1"; echo "::add-mask::$pw"
  kc create users -r "$REALM" -s username=payroll-ci -s enabled=true -s firstName=CI -s lastName=Payroll \
    -s email=payroll-ci@example.invalid -s emailVerified=true
  printf '%s\n' "$pw" | docker compose exec -T keycloak sh -c \
    'read -r pw; /opt/keycloak/bin/kcadm.sh set-password --config /tmp/ci.config -r "$1" --username payroll-ci --new-password "$pw"' sh "$REALM"
  kc add-roles -r "$REALM" --uusername payroll-ci --rolename admin
  web=$(kc get clients -r "$REALM" -q clientId=securepatrol-web --fields id | jq -r '.[0].id')
  kc update "clients/$web" -r "$REALM" -s directAccessGrantsEnabled=true
  token=$(curl -fsS --cacert "$CACERT" -d grant_type=password -d client_id=securepatrol-web -d username=payroll-ci \
    --data-urlencode "password=$pw" -d scope=openid \
    "$BASE/auth/realms/$REALM/protocol/openid-connect/token" | jq -er .access_token)
  echo "::add-mask::$token"
  kc update "clients/$web" -r "$REALM" -s directAccessGrantsEnabled=false

  get() { _gp=$1; shift; curl -fsS --cacert "$CACERT" -H "Authorization: Bearer $token" "$BASE/api/v1/$_gp" "$@"; }
  total=$(get "reports/payroll/monthly?site_id=$site&period=2026-02" | jq -er .totals.gross_rupiah)
  [ "$total" = 50000 ]
  get "payroll/export-templates?site_id=$site" | jq -r '.[] | "\(.id) \(.format)"' > /tmp/templates
  cat /tmp/templates
  while read -r id format; do
    get "reports/payroll/export?site_id=$site&period=2026-02&template_id=$id" -o "/tmp/payroll.$format"
  done < /tmp/templates
  cat /tmp/payroll.csv
  [ "$(tr -d '\r' < /tmp/payroll.csv | awk -F';' 'NR > 1 { n += $NF } END { print n }')" = "$total" ]
  python3 - /tmp/payroll.xlsx "$total" <<'PY'
import re, sys, zipfile
sheet = zipfile.ZipFile(sys.argv[1]).read("xl/worksheets/sheet1.xml").decode()
*guards, total = [int(v) for v in re.findall(r'<c r="H\d+"[^>]*><v>(\d+)</v>', sheet)]  # H = Gross Pay
assert len(guards) == 2 and sum(guards) == total == int(sys.argv[2]), (guards, total)
PY
  [ "$(sql "select count(*) from export_audit where site_id = '$site' and kind = 'payroll'")" = 2 ]

  # A client's own template (D-137): clone Gadjian, rename a column, export with it.
  api() { _am=$1 _ap=$2; shift 2; curl -sS --cacert "$CACERT" -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
    -o /tmp/answer.json -w '%{http_code}' -X "$_am" "$BASE/api/v1/payroll/export-templates$_ap" "$@"; }
  client=$(sql "select client_org_id from sites where id = '$site'")
  bundled=$(awk '$2 == "csv" { print $1 }' /tmp/templates)
  get "payroll/export-templates/$bundled" | jq --arg client "$client" \
    '{client_id: $client, name: "ci clone", format, column_mapping: (.column_mapping | map(if .our_field == "guard_name" then .their_column = "Nama Petugas" else . end))}' > /tmp/clone.json
  code=$(api POST "" -d @/tmp/clone.json); cat /tmp/answer.json; [ "$code" = 201 ]
  clone=$(jq -er .id /tmp/answer.json)
  get "reports/payroll/export?site_id=$site&period=2026-02&template_id=$clone" | tee /tmp/clone.csv
  head -1 /tmp/clone.csv | grep -q 'NIK;Nama Petugas;Jam Kerja'
  [ "$(tr -d '\r' < /tmp/clone.csv | awk -F';' 'NR > 1 { n += $NF } END { print n }')" = "$total" ]
  [ "$(api PUT "/$bundled" -d @/tmp/clone.json)" = 403 ]
  [ "$(api DELETE "/$clone")" = 409 ]
}

phase_internal() {
  expect() { # url code [method]
    got=$(curl -s -o /dev/null -w '%{http_code}' --cacert "$CACERT" -X "${3:-GET}" "$1")
    echo "$1 ${3:-GET} -> $got"
    [ "$got" = "$2" ] || { echo "expected $2" >&2; exit 1; }
  }
  expect "$BASE/metrics" 404
  expect "$BASE/api/metrics" 404
  expect "$BASE/auth/metrics" 404
  expect "$BASE/auth/health/ready" 404
  expect "$BASE:9443/" 403
  expect "$BASE:9443/minio/v2/metrics/cluster" 403
  expect "$BASE:9443/minio/health/live" 403
  expect "$BASE:9443/securepatrol-backups/x" 403
  expect "$BASE:9443/securepatrol-photos/x" 403 PUT
  expect "$BASE:9443/securepatrol-photos/x" 403 DELETE
}

phase_metrics() {
  docker compose exec -T api wget -qO- http://127.0.0.1:8080/metrics | grep -q '^sp_http_requests_total'
  docker compose exec -T notification-worker wget -qO- http://127.0.0.1:9091/metrics \
    | grep -q '^sp_worker_heartbeat_timestamp_seconds'
  for _ in $(seq 1 18); do
    down=$(docker compose exec -T prometheus wget -qO- 'http://127.0.0.1:9090/api/v1/query?query=up' \
      | jq -r '[.data.result[] | select(.metric.job | test("^(api|worker|keycloak|minio|node|postgres|redis|blackbox|alertmanager)$")) | select(.value[1] != "1") | .metric.job] | join(",")')
    n=$(docker compose exec -T prometheus wget -qO- 'http://127.0.0.1:9090/api/v1/query?query=up' | jq '.data.result | length')
    [ "$n" -ge 10 ] && [ -z "$down" ] && { echo "all targets up ($n)"; exit 0; }
    echo "waiting for targets (down: $down, total: $n)"; sleep 10
  done
  docker compose exec -T prometheus wget -qO- 'http://127.0.0.1:9090/api/v1/targets' | jq '.data.activeTargets[] | {job: .labels.job, health, lastError}'
  exit 1
}

phase_backups() {
  docker inspect --format '{{.State.ExitCode}}' "$(docker compose ps -a -q minio-init)" | grep -qx 0
  sh scripts/backup-db.sh ci
  ls -l backups/*-ci/
  docker compose exec -T backup-offsite /usr/local/bin/entrypoint.sh run
  docker compose exec -T backup-offsite /usr/local/bin/entrypoint.sh snapshots
  docker compose exec -T backup-offsite cat /status/securepatrol_offsite.prom | grep -q 'sp_offsite_backup_last_result 1'
}

phase_mirror() {
  s3() { docker compose run --rm --no-deps -T --entrypoint sh minio-init -euc "$1"; }
  backup() { docker compose exec -T backup-offsite /usr/local/bin/entrypoint.sh run; }
  # A fresh container has no /tmp/offsite.env, so -e overrides reach the script.
  broken() { docker compose run --rm --no-deps -T -e "$1" backup-offsite run; }
  snapshot() { docker compose exec -T backup-offsite restic snapshots latest --json | jq -er '.[-1].id'; }
  in_latest() { docker compose exec -T backup-offsite restic dump latest "$1"; }
  result() { docker compose exec -T backup-offsite grep -qx "sp_offsite_backup_last_result $1" /status/securepatrol_offsite.prom; }
  photo="/cache/staging/$MINIO_BUCKET_PHOTOS/ci/sub dir/probe.jpg"
  dump="/cache/staging/$MINIO_BUCKET_BACKUPS/ci/probe.txt"

  s3 'printf ci-photo | mc pipe "sp/$MINIO_BUCKET_PHOTOS/ci/sub dir/probe.jpg"'
  backup
  [ "$(in_latest "$photo")" = ci-photo ]

  # Every mirror fails: the copy already staged is kept, and it is still snapshotted.
  s3 'mc rm "sp/$MINIO_BUCKET_PHOTOS/ci/sub dir/probe.jpg"'
  before=$(snapshot)
  if broken RCLONE_CONFIG_SP_SECRET_ACCESS_KEY=ci-wrong-secret; then
    echo "a failed mirror was reported as a successful backup" >&2; exit 1
  fi
  result 0
  [ "$(snapshot)" != "$before" ]
  [ "$(in_latest "$photo")" = ci-photo ]

  # One bucket fails: the other one still reaches the new snapshot.
  s3 'printf ci-dump | mc pipe "sp/$MINIO_BUCKET_BACKUPS/ci/probe.txt"'
  before=$(snapshot)
  if broken MINIO_BUCKET_PHOTOS=ci-no-such-bucket; then
    echo "a failed mirror was reported as a successful backup" >&2; exit 1
  fi
  result 0
  [ "$(snapshot)" != "$before" ]
  [ "$(in_latest "$dump")" = ci-dump ]

  # The next good run is exact again.
  s3 'mc rm "sp/$MINIO_BUCKET_BACKUPS/ci/probe.txt"'
  docker compose exec -T backup-offsite rmdir /cache/staging/ci-no-such-bucket
  backup
  result 1
  docker compose exec -T backup-offsite test ! -e "$photo"
  docker compose exec -T backup-offsite test ! -e "$dump"
}

# TAQ-121: an unattended run (cron calls offsite.sh directly) never runs `restic init`: not on an
# empty /repo (off-site disk not mounted) and not on a wrong password. A shim records each restic subcommand.
# TAQ-128: a .env replaced by `sed -i` (deploy.sh does that) reaches the next bundle. Contents are never printed.
phase_offsite_guards() {
  failed=""
  # shellcheck disable=SC2016 # expanded inside the container
  guard() { # name, docker compose run options...
    _name=$1; shift
    _out=$(docker compose run --rm --no-deps -T "$@" --entrypoint sh backup-offsite -c '
      mkdir -p /tmp/shim /tmp/unmounted
      printf "#!/bin/sh\necho \"\$1\" >> /tmp/calls\nexec /usr/local/bin/restic \"\$@\"\n" > /tmp/shim/restic
      chmod 755 /tmp/shim/restic
      rc=0; PATH=/tmp/shim:$PATH /usr/local/bin/offsite.sh backup > /tmp/log 2>&1 || rc=$?
      tail -n 5 /tmp/log
      echo "exit=$rc"
      if grep -qx init /tmp/calls; then echo "init=ran"; fi
      if [ -e /tmp/unmounted/config ]; then echo "repo=created"; fi')
    echo "$_out"
    if echo "$_out" | grep -qx 'exit=0'; then failed="$failed TAQ-121($_name: run reported success)"; fi
    if echo "$_out" | grep -qxE 'init=ran|repo=created'; then failed="$failed TAQ-121($_name: restic init ran)"; fi
  }
  guard unmounted-disk -e RESTIC_REPOSITORY=/tmp/unmounted
  guard wrong-password -e RESTIC_PASSWORD=ci-wrong-password

  marker="ci-marker-$(openssl rand -hex 8)"
  sed -i "1i # $marker" .env
  docker compose exec -T backup-offsite /usr/local/bin/entrypoint.sh run
  copy="$RUNNER_TEMP/bundle.env"
  (umask 077 && docker compose exec -T backup-offsite restic dump latest /cache/staging/config/infra.env > "$copy")
  grep -qx "# $marker" "$copy" || failed="$failed TAQ-128(the bundle carries a stale .env)"
  rm -f "$copy"

  [ -z "$failed" ] || die "off-site guards failed:$failed"
}

phase_status_inputs() {
  docker compose exec -T api cat /status/offsite/securepatrol_offsite.prom | grep -qx 'sp_offsite_backup_last_result 1'
  docker compose exec -T api printenv APP_VERSION | grep -qx dev
}

phase_restore_drill() {
  key="postgres/securepatrol-$(date -u +%Y%m%d-%H%M%S).dump"
  sql "insert into backups (object_key, trigger) values ('$key', 'manual')"
  for _ in $(seq 1 36); do
    status=$(sql "select status from backups where object_key = '$key'")
    [ "$status" = succeeded ] && break
    [ "$status" != failed ] || { sql "select error from backups where object_key = '$key'" >&2; exit 1; }
    sleep 5
  done
  [ "$status" = succeeded ]
  docker compose exec -T backup-offsite /usr/local/bin/entrypoint.sh run
  make restore-drill | tee /tmp/drill.log
  grep -q "restore drill passed" /tmp/drill.log
  [ -z "$(docker ps -a -q --filter name=sp-restore-drill)" ]
}

# Without --no-lock restic retries its lock on the read-only mount for minutes, then fails.
phase_restic_readonly() {
  export RESTIC_PASSWORD="$OFFSITE_RESTIC_PASSWORD"
  echo "::add-mask::$RESTIC_PASSWORD"
  docker run --rm -e RESTIC_PASSWORD -v "$RUNNER_TEMP/offsite:/repo:ro" -v "$RUNNER_TEMP/dr:/restore" \
    restic/restic:0.19.1 -r /repo --no-lock restore latest --target /restore
  sudo test -f "$RUNNER_TEMP/dr/cache/staging/config/infra.env"
  # TAQ-130: the restored tree is byte-identical to the staging tree the latest snapshot was taken from.
  # shellcheck disable=SC2016 # expanded by the inner shell
  manifest='cd "$1" && find . -type f -exec sha256sum {} + | LC_ALL=C sort -k 2'
  docker compose exec -T backup-offsite sh -c "$manifest" sh /cache/staging > "$RUNNER_TEMP/live.manifest"
  # shellcheck disable=SC2024 # only the read needs root; the runner writes the manifest
  sudo sh -c "$manifest" sh "$RUNNER_TEMP/dr/cache/staging" > "$RUNNER_TEMP/restored.manifest"
  [ -s "$RUNNER_TEMP/live.manifest" ] || die "empty staging manifest"
  diff "$RUNNER_TEMP/live.manifest" "$RUNNER_TEMP/restored.manifest" || die "restic restore differs from the snapshot source"
  wc -l < "$RUNNER_TEMP/restored.manifest"
}

phase_signer_key_restore() {
  copy=$(mktemp)
  docker compose run --rm --no-deps -T --entrypoint cat signer /keys/signer.key > "$copy"
  fp=$(docker compose run --rm --no-deps -T signer pubkey)
  docker compose run --rm --no-deps -T -v sp-ci-keys:/keys --entrypoint sh signer \
    -c 'umask 277 && cat > /keys/signer.key' < "$copy"
  [ "$(docker compose run --rm --no-deps -T -v sp-ci-keys:/keys signer pubkey)" = "$fp" ]
  docker volume rm sp-ci-keys
  rm -f "$copy"
}

phase_keycloak_rollback() {
  RESTORE_FRESH=1 RESTORE_CONFIRM=keycloak sh scripts/restore-db.sh keycloak backups/*-ci/keycloak.dump
  docker compose up -d --wait --wait-timeout 300 keycloak
  curl -fsS --cacert "$CACERT" "$BASE/auth/realms/$REALM/.well-known/openid-configuration" \
    | jq -e --arg iss "$BASE/auth/realms/$REALM" '.issuer == $iss'
  # The restored database still has the tablet account and its realm config.
  curl -fsS --cacert "$CACERT" -d grant_type=password -d client_id=securepatrol-tablet -d username=tablet-ci \
    --data-urlencode "password=$DEVICE_PW" -d scope=openid \
    "$BASE/auth/realms/$REALM/protocol/openid-connect/token" | jq -e '.access_token | length > 0' >/dev/null
}

phase_rehearsal() {
  docker compose down
  rm -rf secrets
  make preflight
  docker compose up -d --wait --wait-timeout 600 postgres redis minio keycloak api web nginx signer
  sh scripts/keycloak-config.sh
  running=$(docker compose ps --status running --services)
  echo "$running"
  if echo "$running" | grep -qxE 'notification-worker|backup-offsite'; then
    echo "the rehearsal started a service that sends or writes outside" >&2; exit 1
  fi
  curl -fsS --cacert "$CACERT" "$BASE/ready"
}

case $1 in
  setup|offsite-image|gpl-report|signer-chain|keycloak-ports|seed|device-user|public|token|payroll|internal|metrics|backups|mirror|offsite-guards|status-inputs|restore-drill|restic-readonly|signer-key-restore|keycloak-rollback|rehearsal)
    "phase_$(echo "$1" | tr - _)" ;;
  *) die "unknown phase: $1" ;;
esac
