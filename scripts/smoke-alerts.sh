#!/usr/bin/env bash
# Pre-release live-alert smoke (TAQ-7, D-164): sends one real e-mail and one
# real WhatsApp message through GARDA's own channels
# (backend/internal/notification/smoke_test.go, build tag `smoke`).
# A human runs it once before a release; CI never live-sends.
# Runbook: docs/ops/notifications.md, "Pre-release live-alert smoke".
#
# Required environment variables (template: scripts/.env.example):
#   SMTP_SMOKE_HOST         SMTP relay host
#   SMTP_SMOKE_USER         SMTP login
#   SMTP_SMOKE_PASSWORD     SMTP password (never printed)
#   SMTP_SMOKE_FROM         sender address the relay accepts
#   SMTP_SMOKE_TO           mailbox that receives the test e-mail
#   WA_SMOKE_TOKEN          Meta WhatsApp Cloud API access token (never printed)
#   WA_SMOKE_PHONE_ID       WhatsApp Business phone number ID
#   WA_SMOKE_TO             recipient phone, e.g. +6281234567890
#   WA_SMOKE_TEMPLATE       approved template name (one body variable)
#   WA_SMOKE_TEMPLATE_LANG  that template's language code, e.g. id or en_US
# Optional: SMTP_SMOKE_PORT (default 587), WA_SMOKE_API_URL (default
# https://graph.facebook.com/v18.0).
#
# Usage (Go toolchain on PATH):
#   set -a; . scripts/.env; set +a
#   scripts/smoke-alerts.sh
set -euo pipefail

required=(
  SMTP_SMOKE_HOST SMTP_SMOKE_USER SMTP_SMOKE_PASSWORD SMTP_SMOKE_FROM SMTP_SMOKE_TO
  WA_SMOKE_TOKEN WA_SMOKE_PHONE_ID WA_SMOKE_TO WA_SMOKE_TEMPLATE WA_SMOKE_TEMPLATE_LANG
)
for name in "${required[@]}"; do
  value=${!name:-}
  if [[ -z $value || $value == CHANGE_ME ]]; then
    echo "smoke-alerts: $name is unset or still CHANGE_ME" >&2
    exit 1
  fi
done

cd "$(dirname "$0")/../backend"
# All vars are set, so neither test can skip: a pass means both providers accepted.
go test -tags smoke -count=1 -v -run '^(TestSmokeEmail|TestSmokeWhatsApp)$' ./internal/notification/
echo "smoke-alerts: e-mail sent to $SMTP_SMOKE_TO, WhatsApp sent to $WA_SMOKE_TO; check both arrived."
