---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-165 - The admin allow-list denies the stack's own Docker subnet first
- **Status.** accepted (2026-12-22, TAQ-124).
- **Context.** nginx guards `/auth/admin/` and `/auth/realms/master/` with `admin-allow.conf`, rendered from
  `ADMIN_ALLOW_CIDRS`. docker-proxy can make outside traffic arrive from the bridge gateway (e.g. 172.28.0.1). The
  default list held `172.16.0.0/12`, which contains the stack subnet `172.28.0.0/24`, so that traffic was allowed.
- **Decision.** `40-securepatrol.sh` writes `deny ${SP_DOCKER_SUBNET};` as line 1 of `admin-allow.conf`. nginx uses
  the first rule that matches, so the deny wins over any operator entry that overlaps the subnet. `SP_DOCKER_SUBNET`
  gets the same character test as the CIDRs; empty or invalid stops the container. `172.16.0.0/12` leaves the default
  (`10.0.0.0/8 192.168.0.0/16 127.0.0.1/32`) in the entrypoint, `docker-compose.app.yml` and `.env.example`.
- **Consequences.** An operator whose admin LAN is inside `172.16.0.0/12` and who never set `ADMIN_ALLOW_CIDRS` must
  now set it. Localhost (SSH tunnel) is unaffected. CI renders the file and checks a live peer on the stack network
  gets 403 (`ci-infra.yml`).
