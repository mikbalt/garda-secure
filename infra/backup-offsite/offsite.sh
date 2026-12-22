#!/bin/sh
# Off-site backup run (INF-B1/B2/B5/B6). Called by crond inside the
# backup-offsite container:
#   offsite.sh backup        mirror buckets -> staging, restic backup, forget/prune
#   offsite.sh check [5%]    verify repository integrity (+ read a data subset)
#
# Writes Prometheus textfile metrics to /status/securepatrol_offsite.prom
# (read by node-exporter) so a failed or missing run raises an alert.
set -eu

STAGING=/cache/staging
STATUS_DIR=/status
METRICS="$STATUS_DIR/securepatrol_offsite.prom"
LOCK=/tmp/offsite.lock

# crond may not pass the container environment to jobs: entrypoint.sh saves it.
# shellcheck disable=SC1091
[ -f /tmp/offsite.env ] && . /tmp/offsite.env

log() { echo "$(date -u '+%Y-%m-%dT%H:%M:%SZ') offsite: $*"; }

# Keep the existing value of a metric (so a failed run keeps the last success).
metric_value() {
  [ -f "$METRICS" ] || { echo 0; return; }
  v=$(awk -v m="$1" '$1 == m { print $2 }' "$METRICS" | tail -n 1)
  echo "${v:-0}"
}

write_metrics() { # $1 job, $2 result (1 ok / 0 failed)
  now=$(date +%s)
  last_backup_ok=$(metric_value sp_offsite_backup_last_success_timestamp_seconds)
  last_check_ok=$(metric_value sp_offsite_check_last_success_timestamp_seconds)
  backup_result=$(metric_value sp_offsite_backup_last_result)
  check_result=$(metric_value sp_offsite_check_last_result)
  if [ "$1" = backup ]; then
    backup_result=$2
    [ "$2" = 1 ] && last_backup_ok=$now
  else
    check_result=$2
    [ "$2" = 1 ] && last_check_ok=$now
  fi
  mkdir -p "$STATUS_DIR"
  tmp="$METRICS.$$"
  cat > "$tmp" <<EOF
# HELP sp_offsite_backup_last_success_timestamp_seconds Unix time of the last successful off-site backup.
# TYPE sp_offsite_backup_last_success_timestamp_seconds gauge
sp_offsite_backup_last_success_timestamp_seconds $last_backup_ok
# HELP sp_offsite_backup_last_result 1 if the last off-site backup run succeeded, else 0.
# TYPE sp_offsite_backup_last_result gauge
sp_offsite_backup_last_result $backup_result
# HELP sp_offsite_check_last_success_timestamp_seconds Unix time of the last successful restic check.
# TYPE sp_offsite_check_last_success_timestamp_seconds gauge
sp_offsite_check_last_success_timestamp_seconds $last_check_ok
# HELP sp_offsite_check_last_result 1 if the last restic check succeeded, else 0.
# TYPE sp_offsite_check_last_result gauge
sp_offsite_check_last_result $check_result
EOF
  chmod 644 "$tmp"   # node-exporter (nobody) reads it
  mv "$tmp" "$METRICS"
}

# Only a run started by hand (OFFSITE_INIT=1, set by `entrypoint.sh run`) may
# create the repository: to restic an unmounted off-site disk is an empty
# directory, the same as a first run (exit 10), and the scheduled job would
# quietly start a new repository on the system disk (TAQ-121, D-168).
ensure_repo() {
  rc=0
  restic cat config >/dev/null 2>&1 || rc=$?
  case $rc in
    0) return 0 ;;
    10)
      if [ "${OFFSITE_INIT:-0}" != 1 ]; then
        log "no restic repository at $RESTIC_REPOSITORY: is the off-site disk mounted? Mount it, then run make offsite-backup once by hand"
        return 1
      fi
      log "initialising restic repository at $RESTIC_REPOSITORY"
      restic init ;;
    12) log "wrong restic password or no key for $RESTIC_REPOSITORY (OFFSITE_RESTIC_PASSWORD); not touching the repository"; return 1 ;;
    *) log "cannot read the restic repository at $RESTIC_REPOSITORY (restic exit $rc); not touching it"; return 1 ;;
  esac
}

# A part that cannot be copied fails the run but does not stop it: whatever
# could be copied still goes off-site. set -e is off inside a function called
# from `if`, so every failure is handled here.
do_backup() {
  ensure_repo || return 1
  failed=0
  # 1. Buckets -> staging (incremental; sync keeps the mirror exact and deletes
  #    nothing when it meets an error).
  for b in "$MINIO_BUCKET_BACKUPS" "$MINIO_BUCKET_PHOTOS"; do
    log "mirroring bucket $b"
    mkdir -p "$STAGING/$b" || failed=1   # an empty bucket still gets its directory
    # --use-server-modtime: no extra request per object to compare times.
    rclone sync --use-server-modtime "sp:$b" "$STAGING/$b" || { failed=1; log "mirroring bucket $b FAILED"; }
  done
  # 2. Config bundle: .env (contains SETTINGS_ENCRYPTION_KEY), certs + CA key,
  #    Keycloak realm files.
  rm -rf "$STAGING/config"
  mkdir -p "$STAGING/config" || failed=1
  cp /config/infra/.env "$STAGING/config/infra.env" || failed=1
  cp -R /config/certs "$STAGING/config/certs" || failed=1
  cp -R /config/realms "$STAGING/config/realms" || failed=1
  chmod -R go-rwx "$STAGING/config" || failed=1
  # 3. Snapshot + retention.
  log "restic backup"
  restic backup --host "${SERVER_HOST:-securepatrol}" --tag securepatrol "$STAGING" || return 1
  # An incomplete run must not push complete snapshots out of retention.
  if [ "$failed" != 0 ]; then
    log "snapshot taken but incomplete; skipping forget/prune"
    return 1
  fi
  log "restic forget/prune (30 daily, 12 monthly)"
  restic forget --host "${SERVER_HOST:-securepatrol}" --tag securepatrol \
    --keep-daily 30 --keep-monthly 12 --prune
}

do_check() {
  ensure_repo || return 1
  if [ -n "${1:-}" ]; then
    restic check --read-data-subset="$1"
  else
    restic check
  fi
}

job=${1:-backup}
exec 9>"$LOCK"
if ! flock -n 9; then
  log "another run is in progress; skipping $job"
  exit 0
fi

case "$job" in
  backup)
    if do_backup; then write_metrics backup 1; log "backup OK"; else write_metrics backup 0; log "backup FAILED"; exit 1; fi
    ;;
  check)
    if do_check "${2:-}"; then write_metrics check 1; log "check OK"; else write_metrics check 0; log "check FAILED"; exit 1; fi
    ;;
  *) echo "usage: offsite.sh backup|check [subset]" >&2; exit 2 ;;
esac
