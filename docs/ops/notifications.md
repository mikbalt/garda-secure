# Notifications

*Settings → Channels* (`platform-admin` only): SMTP and WhatsApp credentials
(stored encrypted with `SETTINGS_ENCRYPTION_KEY`). Use **Send test** after saving; a
failure shows a short reason (`auth_failed`, `timeout`, `destination_not_allowed`, …)
— the full error is in the API log (`make logs`, message "test notification failed").

Guard rails (protect the stored secrets from being sent elsewhere):
- Changing the SMTP host, port or user, or the WhatsApp API URL or phone
  number ID, requires typing the password/token again.
- SMTP ports: 25, 465, 587 or 2525. A host entered in the UI must resolve to a
  public address; an on-prem relay on a private network must be allow-listed
  with `SMTP_ALLOWED_PRIVATE_NETS=10.0.5.20` (IPs or CIDRs, comma-separated).
  The relay configured in `.env` (`SMTP_HOST`) is always trusted. The check is
  repeated when connecting, so DNS changes cannot bypass it.
- The WhatsApp API URL must start with `https://graph.facebook.com/`; for an
  on-prem gateway set `WHATSAPP_API_URL_ALLOWLIST=https://wa-gw.example.local/`.

WhatsApp Business Cloud API only delivers business-initiated messages through an
**approved template**. Create one in Meta Business Manager with a single body
variable, e.g. `GARDA: {{1}}`, and set its name/language in Settings.

## Live delivery test checklist (TAQ-7)

The code paths are proven by a dry run: `go test ./internal/notification -run DryRun`
(no Docker, no credentials) drives the real e-mail and WhatsApp channels, all
templates in both languages, SMTP/WhatsApp failure answers and the worker's
retry/give-up schedule against an in-process SMTP catcher and a fake WhatsApp
Cloud API. What it cannot prove is that *your* accounts accept the messages.
Before go-live, an operator supplies the following and runs the test once.

CI never live-sends (D-164). Before each release a human runs the
[pre-release live-alert smoke](#pre-release-live-alert-smoke) instead. Hand-running
the checklist below is still required for the first production relay and
WhatsApp template because the smoke sends only one e-mail and one WhatsApp.

**E-mail**
- [ ] SMTP relay host, port (25, 465, 587 or 2525), user and password, and a
      `From` address the relay allows (SPF/DKIM set up for its domain).
- [ ] Set in `.env` (`SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD`,
      `SMTP_FROM`) or in *Settings → Channels*. A relay on a private network also
      needs `SMTP_ALLOWED_PRIVATE_NETS`.
- [ ] A real mailbox to receive the test.

**WhatsApp Business Cloud API**
- [ ] Meta Business account with a verified WhatsApp Business number: its
      **phone number ID** and a permanent system-user **access token**.
- [ ] An **approved** message template with exactly one body variable (e.g.
      `GARDA: {{1}}`), its name and language code (`WHATSAPP_TEMPLATE_NAME`,
      `WHATSAPP_TEMPLATE_LANG`). Without a template only free-text messages
      are sent, which Meta delivers only inside a 24 h customer-service window.
- [ ] `WHATSAPP_API_TOKEN`, `WHATSAPP_PHONE_NUMBER_ID` (and `WHATSAPP_API_URL`
      if not `https://graph.facebook.com/v18.0`) in `.env`, or *Settings → Channels*.
      A non-Meta gateway needs `WHATSAPP_API_URL_ALLOWLIST`.
- [ ] A test recipient phone that is allowed to receive (in Meta's sandbox it
      must be on the allowed-recipient list).

**Run**
1. *Settings → Channels → Send test* for e-mail and WhatsApp. Expected: message
   arrives with the GARDA subject and text. A failure shows `reason`
   (`auth_failed`, `rejected`, `destination_not_allowed`, …); details are in the API log.
2. Fire a test SOS from a tablet at a site that has an e-mail **and** a WhatsApp
   rule; both must arrive and the *Notification log* rows must turn `sent`.
3. Break one channel on purpose (wrong password) and confirm the row retries
   (SOS: 10 s, 20 s, 30 s, then every minute) and that an `ops_sos_undelivered`
   alert reaches the ops recipients when it gives up.
4. Check the e-mail renders in the target clients (Indonesian characters in the
   subject) and the WhatsApp text is not truncated.

Never paste real tokens or passwords into tickets, PRs or chat.

## Pre-release live-alert smoke

**When:** once before every release, after the last backend change, from a
machine with Go (see `backend/go.mod`) and bash. It proves that a real SMTP relay
and the Meta WhatsApp Cloud API accept a message sent by GARDA's own `email` and
`whatsapp` channels (`scripts/smoke-alerts.sh` runs
`backend/internal/notification/smoke_test.go`, `//go:build smoke`). CI does not
run it (D-164).

**Fill the vars:** `cp scripts/.env.example scripts/.env` (gitignored) and
replace every `CHANGE_ME`:

| Var | Where it comes from |
|---|---|
| `SMTP_SMOKE_HOST` | SMTP relay host from the mail provider |
| `SMTP_SMOKE_USER` | login of the sending mailbox |
| `SMTP_SMOKE_PASSWORD` | that mailbox's password or app password |
| `SMTP_SMOKE_FROM` | `From` address the relay allows (SPF/DKIM set up) |
| `SMTP_SMOKE_TO` | a mailbox you can read |
| `WA_SMOKE_TOKEN` | Meta Business Manager: permanent system-user access token |
| `WA_SMOKE_PHONE_ID` | Meta WhatsApp Manager: phone number ID of the business number |
| `WA_SMOKE_TO` | a phone you can read, international format (`+62...`); on Meta's sandbox it must be an allowed recipient |
| `WA_SMOKE_TEMPLATE` | name of an approved template with one body variable (e.g. `GARDA: {{1}}`) |
| `WA_SMOKE_TEMPLATE_LANG` | that template's language code (`id`, `en_US`, ...) |

Optional: `SMTP_SMOKE_PORT` (default 587; 465 uses implicit TLS) and
`WA_SMOKE_API_URL` (default `https://graph.facebook.com/v18.0`).

**Run** from the repo root:

```bash
set -a; . scripts/.env; set +a
scripts/smoke-alerts.sh
```

The script refuses to start (exit 1) and names the first var that is unset or
still `CHANGE_ME`. It never prints the password or token.

**Success:** exit code 0, output ending in

```
--- PASS: TestSmokeEmail (...)
--- PASS: TestSmokeWhatsApp (...)
PASS
ok  	github.com/securepatrol/backend/internal/notification	...
smoke-alerts: e-mail sent to <SMTP_SMOKE_TO>, WhatsApp sent to <WA_SMOKE_TO>; check both arrived.
```

and, within a minute, one e-mail with subject `GARDA smoke (TAQ-7) <UTC time>`
in the `SMTP_SMOKE_TO` mailbox and one WhatsApp message on the `WA_SMOKE_TO`
phone. A `--- FAIL` line names the provider and its error (e.g. SMTP 535 = wrong
login, WhatsApp 401 = expired token, 132001 = template name/language unknown).
Delete `scripts/.env` afterwards, or keep it only on an encrypted disk.

*Settings → Notification rules*: per site, which events go to which e-mail/phone.
*Settings → Notification log*: failed deliveries show a translated reason (a
WhatsApp row leads with "Pengiriman WhatsApp gagal. Coba lagi atau hubungi vendor.")
and can be retried (one more attempt). The raw error is in the worker log
(`make logs`, "delivery failed" with `reason`, `provider_status`, `provider_code`).

How delivery works: every notification is written to `notification_log` in the
same database transaction as the SOS/incident/... that caused it. The worker
claims due rows straight from Postgres (several sender goroutines,
`NOTIFY_WORKERS`, default 4); one sender serves only SOS so an SOS never waits
behind a slow mail server. Redis only wakes the senders up faster — with Redis
down, notifications still go out within ~2 s. Every send has a 30 s timeout.
SOS deliveries retry 10 s, 20 s, 30 s, then every minute for 30 minutes before
they are marked `failed`; other events retry after 30 s, 2, 10 and 30 minutes.

Operator alerts come from two independent paths — configure both before go-live:

* **Ops alerts from the app** (install-wide, not per site, sent through the channels
  above): a `platform-admin` configures recipients via
  `/api/v1/notifications/ops-rules` (web UI to follow) for
  `ops_backup_failed`, `ops_backup_stale` (no successful backup for 26 h),
  `ops_sos_undelivered` (an SOS delivery gave up, or an SOS fired at a site with
  no SOS rule), `ops_job_failing` (a scheduled job failed 5 times in a row) and
  `ops_tenancy_inconsistent` (client company data no longer fits `VENDOR_REALM` /
  `KEYCLOAK_REALMS`; daily, count only, details in the API log).
  Configure at least one e-mail **and** one WhatsApp recipient for
  `ops_sos_undelivered` and the backup alerts.
* **Alertmanager** ([Monitoring](monitoring.md)) for the platform itself — worker down, SOS unacknowledged,
  notifications failing, backups, disk, certificates — e-mailed via `ALERT_*` in
  `.env`; it also works when the app's own channels are broken.

## Daily anchor (TAQ-22, D-131)

Each site's newest signed chain head is e-mailed (and/or sent by WhatsApp) once
per site-local day as a copy outside the server. A client can later check
their archived e-mail against the server's export with
`garda-verify --anchor email.eml bundle.zip` (see `docs/chain-verification.md`).

Configure recipients in *Settings -> Alert rules* like any other event:
event `Daily anchor`, channel `email` and/or `whatsapp`, one rule per
recipient. The scheduler sends from **06:00 site time** for every active
site. A day with no new seal still sends the message with a loud line
("No new seal today. Last anchor: <hash> at <sealed_at>.") so a silent
skip cannot hide a suppressed signer; a site that was never signed is
skipped until the first seal lands. Delivery uses the ordinary
`notification_log` outbox and the TAQ-7 retry schedule (normal lane,
~43 minutes total) -- a mail or WhatsApp outage longer than that drops
*that* day's attempt; tomorrow's job sends the latest head again.

Operators can confirm a historic anchor without the client's e-mail:
`GET /api/v1/audit/anchor/<site-id>/<yyyy-mm-dd>` (platform-admin of a signer
realm) returns the chain-head hash and `sealed_at` for that local day and the
anchor block `garda-verify --anchor` consumes.

## Push notifications

GARDA can push alerts to **browsers** of dashboard users (Web Push with VAPID
keys — Chrome, Edge, Firefox, Safari incl. iPhone/iPad when GARDA is added to
the Home Screen) and to the **tablet app** (Firebase Cloud Messaging). Both
are optional and independent; `GET /api/v1/push/config` shows what is on. Push
is best effort and comes **on top of** the e-mail/WhatsApp rules — keep SOS
rules configured (an SOS without them still raises `ops_sos_undelivered`).
Users turn push on per browser and choose events in their profile menu →
*Notifications*; the event list and defaults are in `docs/api.md`
(*Push notifications*).

**Browser push (VAPID).** `make env` (`scripts/gen-env.sh`) generates the key
pair and sets `WEBPUSH_SUBJECT=https://<SERVER_HOST>`. For an existing `.env`:

```bash
docker compose run --rm --no-deps api vapid-keys   # prints both lines
# add them to infra/.env, plus a contact the push services may use:
#   WEBPUSH_SUBJECT=mailto:ops@your-company.co.id   (or https://<SERVER_HOST>)
make preflight && make up                          # api + worker restart
```

`make preflight` checks that the public key belongs to the private key and
that the subject is `mailto:` or `https://`. Keep the pair forever: a new pair
silently ends every browser subscription (users must turn push on again).
Browser endpoints must be on a known push service (FCM, Mozilla, Apple,
Windows); a corporate push proxy can be added with `WEBPUSH_ALLOWED_HOSTS`.
The server needs outbound HTTPS to the push services (`fcm.googleapis.com`,
`*.push.services.mozilla.com`, `*.push.apple.com`, `*.notify.windows.com`,
`android.googleapis.com`); they are public hosts, the SSRF guard only blocks
private addresses. The web app must be served over HTTPS (it is) for browsers
to allow push.

**Tablet push (FCM).** Setup and a test message: *Enabling push (FCM)* below.

**SOS reminders.** `sos_unacknowledged` fires `SOS_ESCALATE_AFTER` (3 min)
after an SOS that nobody acknowledged, then every `SOS_ESCALATE_EVERY` (5 min),
3 times at most — by push and to any e-mail/WhatsApp rule for that event
(Settings → Notification rules, card "SOS not acknowledged").

**Privacy (UU PDP).** Web push payloads are encrypted end to end (RFC 8291):
the push service (Google, Mozilla, Apple, Microsoft) only sees metadata — the
endpoint, size, time, TTL and urgency, not the text. **FCM messages to tablets
pass Google's servers in readable form** (title/body with guard and site
names); mention Google as a processor in the privacy notice, or keep tablet
push off. Subscriptions store only the endpoint, keys and a device label;
push deliveries are deleted 30 days after they finished. Users who have not
signed in for `PUSH_AUDIENCE_MAX_AGE` (30 days) stop receiving pushes; an
admin disabling a user in *Users* removes their subscriptions at once.

**Troubleshooting.** No browser notification: the user's *Notifications* page
shows the state (blocked by the browser, not supported, iOS needs Home Screen)
and *Send test*; each device shows its last delivery and last error. A push
service answering 404/410 deletes the subscription (the browser unsubscribed
or the user cleared site data) — the user turns it on again. Metrics:
`sp_push_sent_total{kind,event,result}` on the worker (and the API for test
pushes); push failures never trigger the e-mail/WhatsApp alert rules.

## Enabling push (FCM)

Tablet push needs two things from **one** Firebase project: four public values
built into the APK, and a service-account key on the server. Without them the
stack runs normally and tablets poll.

| What | Where it goes | Used by |
|---|---|---|
| `SP_FCM_API_KEY`, `SP_FCM_APP_ID`, `SP_FCM_PROJECT_ID`, `SP_FCM_SENDER_ID` | GitHub repository secrets (*Settings → Secrets and variables → Actions*) | release APK build (`ci-mobile.yml`) |
| Service-account key (JSON) | `infra/secrets/fcm-service-account.json` on the server; compose mounts it and sets `FCM_CREDENTIALS_FILE` | `api` and `notification-worker` |

Keep the four secret names exactly as above. If one is missing or renamed, the
release build still succeeds, but with push off (CI notice "Push disabled").

1. In the [Firebase console](https://console.firebase.google.com) create a
   project (e.g. `garda-prod`) and add an Android app with the package name
   `id.co.garda.tablet`.
2. Copy the four values from *Project settings → General* into the GitHub secrets
   ([mobile/README.md](../../mobile/README.md) says which is which).
3. Build a release APK (a `v*` tag, or run *CI — Mobile* by hand). The build log
   says `Push (FCM) enabled for Firebase project ...`. Install it on the tablets.
4. *Project settings → Service accounts → Generate new private key* gives the JSON
   file. Its account needs the role *Firebase Cloud Messaging API Admin* (the default
   Firebase Admin SDK account works). Make sure the *Firebase Cloud Messaging API
   (V1)* is enabled in Google Cloud.
5. Copy it to the server: `install -m 644 key.json infra/secrets/fcm-service-account.json`
   (the directory is 0700; the container user needs read access). Never commit it.
6. `make preflight && make restart` (`api` and `notification-worker` read the file
   only at start).

**Check the server.** `docker compose logs api notification-worker | grep -i fcm`:

| Log line | Meaning |
|---|---|
| `push notifications` with `"fcm":true` | on |
| `FCM disabled: FCM_CREDENTIALS_FILE is not set, missing or empty` (info, once per start) | off; normal without Firebase |
| `FCM disabled: FCM_CREDENTIALS_FILE is not a valid service-account key` (error) | wrong or damaged file; preflight reports it too |

**Check the tablet.** *About this tablet* shows push *Active*, and
*Settings → Tablets* in the web app shows "Push on".

**Send a test message.** This sends a harmless notification straight to one
approved tablet. It raises no SOS and writes nothing to GARDA. Run it in `infra/`
with bash (needs `jq`, `openssl`, `curl`):

```bash
TOKEN=$(docker compose exec -T postgres psql -U <POSTGRES_USER> -d <POSTGRES_DB> -At \
  -c "SELECT push_token FROM devices WHERE name = '<tablet name>' AND push_token IS NOT NULL")
KEY=secrets/fcm-service-account.json
b64() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
JWT=$(printf '{"alg":"RS256","typ":"JWT"}' | b64).$(jq -jc '{iss: .client_email,
  scope: "https://www.googleapis.com/auth/firebase.messaging",
  aud: "https://oauth2.googleapis.com/token", iat: (now | floor), exp: (now + 600 | floor)}' "$KEY" | b64)
SIG=$(printf %s "$JWT" | openssl dgst -sha256 -sign <(jq -r .private_key "$KEY") | b64)
ACCESS=$(curl -fsS https://oauth2.googleapis.com/token --data-urlencode "assertion=$JWT.$SIG" \
  --data-urlencode grant_type=urn:ietf:params:oauth:grant-type:jwt-bearer | jq -r .access_token)
jq -nc --arg token "$TOKEN" '{message: {token: $token, android: {priority: "high", ttl: "300s"},
  data: {type: "patrol_not_started", site_id: "", ref_id: "test", title: "GARDA push test", body: "Tes notifikasi"}}}' |
  curl -sS "https://fcm.googleapis.com/v1/projects/$(jq -r .project_id "$KEY")/messages:send" \
    -H "Authorization: Bearer $ACCESS" -H 'Content-Type: application/json' -d @-
```

| Answer | Meaning |
|---|---|
| `{"name": "projects/.../messages/..."}` | Google accepted it: "GARDA push test" appears on the tablet within seconds, also when the app is in the background. Tapping it opens the home screen |
| 403 `SENDER_ID_MISMATCH` | the APK was built for another Firebase project than the service account |
| 404 `UNREGISTERED` | old token (e.g. app reinstalled): restart the app, it registers its current token |
| 400 `INVALID_ARGUMENT` | often an empty `TOKEN`: the tablet has no token, or the name is wrong |

Accepted but nothing on the tablet: check the notification permission (*About this
tablet*), battery saving, and that the app was not force-stopped.

**Then test the whole path** once at a test site with two approved tablets (a real
SOS alerts everyone in that site's rules, so tell them first): raise an SOS on one;
the other rings within seconds instead of at its next poll. The worker's deliveries:

```bash
docker compose exec -T postgres psql -U <POSTGRES_USER> -d <POSTGRES_DB> -c \
  "SELECT created_at, event_type, status, attempts, last_error FROM notification_log WHERE channel = 'fcm' ORDER BY created_at DESC LIMIT 10"
```

Tablets get `sos`, `sos_ack`, `patrol_not_started`, `device_status` and `sync`
messages. A missed patrol SLA (`sla_missed`) goes to browsers and to the
e-mail/WhatsApp rules, not to tablets.

To rotate the key: generate a new one, replace the file, restart, then delete the
old key in Firebase. Tablets register their token themselves (`PUT
/device/push-token`) and lose it when revoked or when FCM answers that it is gone.
