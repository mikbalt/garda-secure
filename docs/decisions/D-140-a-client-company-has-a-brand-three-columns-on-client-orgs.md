---
status: Accepted
date: 2026-12-16
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-140 - A client company has a brand: three columns on `client_orgs` (TAQ-26)
- **Status.** accepted 2026-12-16. Client/vendor surface PR 4.
- **Context.** Clients should see their own logo, colour and name in the web app and on reports.
- **Decision.** Migration 027 adds `brand_name`, `brand_primary_hex` and `brand_logo_key`. Unrestricted vendor admins set
  them in Settings > Client companies. A client user's `/me` carries the brand when all their visible sites belong to one
  client. PDFs use the brand of the site's client. GARDA's name stays visible.
- **Single-tenant skip rule.** `VENDOR_REALM` is the only gate. While it is empty, `PUT /clients/:id/brand` is not
  registered (404), `/me` says `branding_enabled: false` and carries no brand, the web hides Settings > Client companies,
  and PDFs keep the default header, also when the columns still hold a brand.
- **Alternatives.** A `brand_settings` table: rejected, a one-to-one join for three fields. Choosing the brand by the
  `client_org` claim: rejected, users of a client's own realm have none. Colouring buttons and text: rejected, contrast.
- **Consequences.** An install without `VENDOR_REALM` has no branding. CSV, XLSX, e-mail and the login page are not branded.
- **References.** `017_client_orgs.up.sql:5`, `handler/clients.go:25`, `export/pdf.go:39`. Builds on D-097, D-108, D-113.
