---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: [D-191]
---
# D-189 - Notification dates in the site's language; Keycloak login in Indonesian by default
- **Status.** accepted (2026-12-22, TAQ-147, TAQ-152, TAQ-153, TAQ-154). No migration, no API change.
- **Context.** The buyer QA tour (2026-12-22) found English in the first screens and messages an Indonesian owner
  meets: the SOS WhatsApp/e-mail text said "pada 22 Dec 18:37:02" (Go layouts only know English months), every
  Keycloak login, OTP enrolment and password page was English because realm i18n was off, the install doc's
  command lacked the required `--ghcr-token`, and at 390 px the SOS card's text ran under its timer.
- **Decision.**
  - Notification text formats dates through `notification.FormatDate`, `FormatClock` and `FormatDateTime`, in the
    site's zone and notification language (`SiteConfig.Language`): Indonesian "22 Desember 2026 pukul 18.37",
    English "22 December 2026 18:37". Every `"02 Jan ..."` layout in staged events (SOS, SOS escalation, incident,
    late clock-in, absent, clock-in review, patrol not started, SLA miss) uses them; the seconds are dropped.
    ISO dates in the daily anchor and ops backup mails stay as they are (locale-neutral, meant for verification).
  - Client realms have `internationalizationEnabled`, `defaultLocale: id` and `supportedLocales: [id, en]`, in
    `realm-template.json` and the shipped realms (new installs) and applied by `keycloak-config.sh` (existing
    realms, every `make up`/deploy). Keycloak 26.8 ships Indonesian login messages (`messages_id`), so there is no
    custom theme. A browser that asks for English still gets English; every other browser gets Indonesian.
    `ci-infra.yml` asserts the three realm fields.
  - The web SOS announcement reads "{guard} menekan SOS pada {date} pukul {time}".
- **Test.** `backend/internal/notification/timefmt_test.go`; `web/src/components/SosBanner.test.tsx`
  ("pada ... pukul ..."); verify journey `sos-phone-card.mjs` (no overlap or clipping at 390 and 375 px); the
  realm-contract jq step in `ci-infra.yml`.
