#!/bin/sh
# The owner's account (D-197): realm role `admin` in the first realm of
# KEYCLOAK_REALMS, found by GARDA_OWNER_EMAIL (infra/.env). install.sh runs it
# once the stack is healthy; it is idempotent.
#   sh scripts/owner-account.sh [DISPLAY-NAME]     (default Pemilik)
# - Missing account: the temporary password comes from infra/secrets/owner-password
#   (0600), generated there first when absent, so a crash between the two reuses
#   it. The account JSON, with the password, goes to kcadm on stdin, never argv.
# - Existing account: never reset. The admin role is (re)granted, which is a no-op
#   when held. Once the owner has set their own password (no UPDATE_PASSWORD left)
#   the password file is deleted.
# OTP enrolment at first sign-in is the realm's policy (D-034).
set -eu
. "$(dirname -- "$0")/lib.sh"
load_env "$INFRA_DIR/.env"

email=${GARDA_OWNER_EMAIL:-}
[ -n "$email" ] || die "GARDA_OWNER_EMAIL is empty in infra/.env: set the owner's e-mail there and run again"
realm=${KEYCLOAK_REALMS%%,*}
name=${1:-Pemilik}
pwfile="$INFRA_DIR/secrets/owner-password"
CFG=/tmp/kcadm-owner.config

kc() { compose exec -T keycloak /opt/keycloak/bin/kcadm.sh "$@" --config "$CFG"; }
lookup() { kc get users -r "$realm" -q "email=$email" -q exact=true --fields id,requiredActions; }
json_escape() { sed 's/[\\"]/\\&/g'; }
user_id() { printf '%s\n' "$1" | sed -n 's/.*"id" *: *"\([^"]*\)".*/\1/p' | head -n 1; }
# Meets the realm's password policy (realm-template.json).
strong() { case $1 in *[A-Z]*) case $1 in *[0-9]*) return 0 ;; esac ;; esac; return 1; }

kc_login "$CFG"
found=$(lookup)
if [ -z "$(user_id "$found")" ]; then
  if [ ! -s "$pwfile" ]; then
    pw=''
    until [ "${#pw}" -ge 24 ] && strong "$pw"; do pw=$(openssl rand 24 | b64url); done
    ( umask 077 && mkdir -p "$INFRA_DIR/secrets" && printf '%s\n' "$pw" > "$pwfile.new" ) \
      && chmod 600 "$pwfile.new" && mv "$pwfile.new" "$pwfile"
    pw=''
  fi
  info "creating the owner account $email in $realm"
  {
    printf '{"username":"%s","email":"%s","emailVerified":true,"enabled":true,"firstName":"%s",' \
      "$(printf '%s' "$email" | json_escape)" "$(printf '%s' "$email" | json_escape)" "$(printf '%s' "$name" | json_escape)"
    printf '"credentials":[{"type":"password","temporary":true,"value":"'
    head -n 1 "$pwfile" | tr -d '\r\n' | json_escape
    printf '"}]}\n'
  } | kc create users -r "$realm" -f -
  found=$(lookup)
  [ -n "$(user_id "$found")" ] || die "the owner account $email was not created in $realm"
else
  info "owner account $email exists in $realm: kept"
fi
kc add-roles -r "$realm" --uid "$(user_id "$found")" --rolename admin
case $found in
  *UPDATE_PASSWORD*) ;;
  *) if [ -f "$pwfile" ]; then
       rm -f "$pwfile"
       info "the owner has set their own password: removed $pwfile"
     fi ;;
esac
