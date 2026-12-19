---
status: Accepted
date: 2026-12-11
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-126 - Licence enforcement model: trust-based, LICENSE only ([TAQ-68](https://linear.app/taqyudin/issue/TAQ-68))
- Status: accepted 2026-12-11.

No runtime licence check, no licence key, no hard gate. The product is governed by the proprietary [LICENSE](../../LICENSE) file and the `UNLICENSED` manifest (D-105). Supersedes the open "licence enforcement" question of TAQ-68 on the trust-based option.

- **Why not a key.** GARDA is self-hosted; a hard gate would need a phone-home or an offline-licence file, both of which raise the deployment surface area the standard support tier (D-127) is explicitly not sized for. Audit and recourse are through the proprietary licence and the customer contract, not the code.
- **Scope.** Applies to the GARDA product only. Third-party components keep their own licences (see `LICENSE` and each image's notice file, D-107).
- **Related.** D-105 (proprietary licence + `UNLICENSED` manifest), D-107 (off-site backup image licence notices), D-127 (support scope).
