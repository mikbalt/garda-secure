---
status: Accepted
date: 2026-12-23
supersedes: []
superseded_by: []
amends: [D-189]
amended_by: []
---
# D-191 - GARDA login theme, Indonesian only (amends D-189)
- **Status.** accepted (2026-12-23, TAQ-159). No migration, no API change.
- **Context.** D-189 turned on Keycloak's own Indonesian login messages but kept English selectable and the stock
  Keycloak page. The owner and every guard company user read Indonesian; a language picker and Keycloak's look on
  the first screen they meet make GARDA look unfinished, and a browser set to English still got English pages.
- **Decision.**
  - Login theme `garda` in `infra/keycloak/themes/garda/login/`: parent `keycloak.v2`, only locale `id`, the GARDA
    wordmark above the realm name, headline "Masuk ke GARDA". `messages_id.properties` overrides Keycloak 26.8's
    Indonesian where the ticket names the copy ("Nama pengguna atau email", "Lupa kata sandi?", "Nama pengguna
    atau kata sandi salah.") and fills the seven keys Keycloak has no Indonesian for, so nothing falls back to
    English. The two lockout messages read exactly like the wrong-password message, as Keycloak's do, so the page
    does not reveal that brute-force protection locked an account.
  - `en` is dropped: client realms have `supportedLocales: [id]`, `defaultLocale: id` and `loginTheme: garda` in
    `realm-template.json` and the shipped realms (new installs), applied by `keycloak-config.sh` to existing
    realms on every `make up`/deploy. With one locale Keycloak shows no language picker, and every browser gets
    Indonesian. Why: the people who sign in are Indonesian guard-company staff, the login page is the first GARDA
    screen they see, and the owner asked for it in Indonesian only (TAQ-159); an English login is a second copy to
    keep right, and Keycloak's English fills any gap. Only the login changes: the web and tablet apps keep their
    English + Bahasa Indonesia switch (PRD OQ-7).
  - `docker-compose.yml` mounts the theme read-only into the Keycloak container.
  - The wordmark is a placeholder (`TODO(TAQ-50)` in the SVG) until the TAQ-50 brand mark lands.
- **Test.** The realm-contract jq step in `ci-infra.yml` asserts `supportedLocales == ["id"]` and
  `loginTheme == "garda"`; `test-e2e-stack.sh` (phase public) fetches the login page from the Docker stack and
  greps "Masuk ke GARDA".
