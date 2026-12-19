---
status: Accepted
date: 2026-12-11
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-127 - Support scope: Standard tier, business-hours WIB, product bugs only ([TAQ-69](https://linear.app/taqyudin/issue/TAQ-69))
- Status: accepted 2026-12-11.

One support tier: **Standard.** Response window Monday to Friday, 09:00 – 18:00 **WIB** (UTC+07:00). In scope: bugs in the GARDA product (backend, web, tablet). Out of scope: deployment, day-to-day operations, infrastructure, on-site physical security. The GARDA team **does not SSH into customer servers**; there is no managed tier — self-hosted installs are customer-operated (the customer holds root, backup keys and signer keys).

- **Doc.** [SUPPORT.md](../../SUPPORT.md) at the repo root: tier, window, in/out of scope and escalation (open a GitHub Issue with version + repro + redacted logs). README links to it from the Support section.
- **Why one tier.** Matches the licence model (D-126, trust-based) and the installer story (TAQ-35, D-096, one-command install the customer runs); a managed tier would need an operations SLA and a customer-access channel that D-125 and the private-CA story deliberately exclude.
- **Related.** D-096 (one-command installer), D-105 / D-126 (licence), D-125 (private CA, customer-held keys).
