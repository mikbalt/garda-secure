# Support

GARDA is self-hosted software. Every install runs on the customer's own server,
operated by the customer. This page says what support the GARDA team gives, and
what the customer looks after.

## Tier

Standard. One tier only; there is no managed tier. See
[D-127](docs/decisions/D-127-support-scope-standard-tier-business-hours-wib-product-bugs.md) for the decision, and [D-126](docs/decisions/D-126-licence-enforcement-model-trust-based-license-only-taq-68.md) for the
licence model (trust-based, see [LICENSE](LICENSE)).

## Response window

Business hours, **WIB (UTC+07:00), Monday to Friday, 09:00 – 18:00.** Outside
those hours, open the issue anyway — it will be picked up on the next business
day.

## In scope

- Bugs in the GARDA product (backend API, web dashboard, tablet app).

## Not in scope

- Deployment on the customer's server (installing Docker, running
  `install.sh`, DNS, firewall, nginx config beyond what the installer sets).
- Day-to-day operations: backups, restores, upgrades, log rotation, disk
  monitoring, certificate renewal.
- Infrastructure: the server itself, the network, the client Keycloak realm
  setup beyond what the installer sets, the tablets' MDM.
- On-site physical security.
- The customer's own data, workflows, or staff policies.

The GARDA team **does not SSH into customer servers.** Self-hosted installs are
customer-operated: the customer holds the root credentials, the backup keys and
the signer keys.

## Escalation

Open a **GitHub Issue** on
[mikbalt/garda-secure](https://github.com/mikbalt/garda-secure/issues/new) with:

1. The product version (`/health` on the web UI shows the backend version,
   `/about` the web build).
2. Repro steps that a stranger can follow on a clean install.
3. The backend and web logs around the failure (`docker compose logs api web`),
   redacted for secrets.
4. If the bug involves a tablet, the model, the Android version and the tablet
   outbox screen.

Security issues: see [SECURITY.md](SECURITY.md) when published; until then, open
a private security advisory on the same GitHub repo.
