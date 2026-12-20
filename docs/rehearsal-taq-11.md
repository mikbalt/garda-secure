# Rehearsal on a copy (24 → 26) — done 2026-11-23 (TAQ-11)

Record moved from the runbook (TAQ-117). Procedure it rehearsed: [Upgrading Keycloak](ops/keycloak.md#upgrading-keycloak-24--26-and-every-later-26x-release); the step numbers below are its steps.

Never rehearse on the production stack. Use a scratch copy of `infra/` with its own
Compose project, subnet and no fixed host ports, so it cannot touch the running stack:

```bash
cp -R infra /tmp/kc-rehearsal && cd /tmp/kc-rehearsal && rm -rf .env backups secrets nginx/certs
sh scripts/gen-env.sh kc-rehearsal.test         # fresh secrets: never reuse production's
# .env: COMPOSE_PROJECT_NAME=kcrehearse  SP_DOCKER_SUBNET=172.29.77.0/24
#       COMPOSE_FILE=docker-compose.yml:docker-compose.rehearsal.yml
# docker-compose.rehearsal.yml: postgres/nginx `ports: !override []`, keycloak `127.0.0.1:18081:8080`
docker compose up -d postgres keycloak   # (phase 1: image quay.io/keycloak/keycloak:24.0.5 + the 24 env, see git show 3eef4ac^:infra/docker-compose.yml)
# restore the production keycloak dump into it:  RESTORE_FRESH=1 RESTORE_CONFIRM=keycloak sh scripts/restore-db.sh keycloak <dump>
sh scripts/backup-db.sh pre-kc26                # the rollback point
# switch to the pinned 26 image, `docker compose up -d keycloak`, then `sh scripts/keycloak-config.sh`
docker compose down -v                          # tear down: no scratch container or volume may remain
```

A dump of the real installation is the best input; it only exists as a 24 database
before the upgrade (the production stack was already moved to 26.8, so the rehearsal
used the two realm files in `infra/keycloak/realms` imported into a real Keycloak 24.0.5,
plus users with password and OTP, an offline tablet session; 7 users in 3 realms).
Compare before/after with SQL on `realm`, `user_entity`, `credential`, `offline_user_session`.

Result: the 24.0.5 database booted on 26.8.0 (Compose healthy 17 s after start; tiny database
— expect longer with many sessions); the log shows the model migrations 25.0.0, 26.0.0, 26.1.0 … for all
realms and no errors. Unchanged: 3 realms, 24 clients, users per realm, 9 credentials (the
`password` and `otp` rows are byte-identical: same md5 over id/user/type/secret/credential data),
the offline session; an offline refresh token issued **before** the upgrade still refreshed
on 26.8; an OTP code validated for the migrated TOTP user (and again on 24.0.5 after the
rollback). Changed, as expected: `keycloak_role` 142 → 157 (new built-in roles of 26) and
`migration_model` 24.0.5 → 26.8.0. `scripts/keycloak-config.sh` ran clean on the migrated copy.
**Rollback** (step 6) was exercised: `RESTORE_FRESH=1 … restore-db.sh keycloak
<pre-upgrade dump>` produced a database whose snapshot was identical to the pre-upgrade one and
Keycloak 24.0.5 started on it and accepted the OTP user again. Notes from the run:
`restore-db.sh` restarts Keycloak only if it was running when you started it — after a
rollback always run `scripts/deploy.sh <previous>` / `docker compose up -d keycloak` (step 3).
The OTP check is the weakest part of the rehearsal: the secret was imported through the
admin API, not enrolled in the browser, and my first code computation (secret decoded as
Base32) was accepted by 24.0.5 but not by 26.8, while the raw secret string as HMAC key was
accepted by 26.8 and again by 24.0.5 after the rollback. The stored row did not change, so treat
it as a test-harness effect, but **verify OTP with a real authenticator on production** (the web
login with OTP in step 5) before announcing the upgrade done. **Not covered:** the rehearsal used no
nginx/API (so `keycloak-smoke.sh` was not run — it needs the full stack: run it on the
production host after the real upgrade) and no production-sized session tables.
