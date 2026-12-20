#!/bin/sh
# up.sh [--build] [--no-keycloak] — the one start sequence of the full stack
# (make up, deploy.sh, ci-e2e-stack.yml): signer key, `compose up --wait`,
# Keycloak sync.
#   --build        build every service that has a build: section first (VERSION=dev)
#   --no-keycloak  skip keycloak-config.sh (deploy.sh pins .env before it runs it)
# Environment: UP_WAIT_TIMEOUT  seconds for `up --wait` (default 600).
set -eu
. "$(dirname -- "$0")/lib.sh"

build='' keycloak=1
for arg; do
  case $arg in
    --build) build=1 ;;
    --no-keycloak) keycloak= ;;
    *) die "usage: $0 [--build] [--no-keycloak] (got '$arg')" ;;
  esac
done

if [ -n "$build" ]; then
  info "building images"
  compose build
fi

info "signer key (created once, on its own volume)"
sh "$INFRA_DIR/scripts/signer-key.sh"

info "starting the stack"
compose up -d --no-build --remove-orphans --wait --wait-timeout "${UP_WAIT_TIMEOUT:-600}"

if [ -n "$keycloak" ]; then
  sh "$INFRA_DIR/scripts/keycloak-config.sh"
fi
