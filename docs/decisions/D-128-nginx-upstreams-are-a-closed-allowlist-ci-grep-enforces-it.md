---
status: Accepted
date: 2026-12-11
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-128 - nginx upstreams are a closed allowlist; CI grep enforces it structurally ([TAQ-10](https://linear.app/taqyudin/issue/TAQ-10))
- Status: accepted 2026-12-11.

nginx (`infra/nginx/nginx.conf`) may only `proxy_pass` to four named upstreams: `api_backend`, `web_frontend`, `keycloak_backend`, `minio_backend`. No catch-all `proxy_pass`, no wildcard upstream, no `proxy_pass` to a unix socket, and no `proxy_pass` / `root` / `alias` that reaches `/srv/garda-agent/*` or `/var/lib/garda-host-agent/*`. The invariant is encoded as a CI gate (`infra/scripts/check-nginx-upstreams.sh`, run by `ci-infra.yml` → *validate-nginx*), not a comment: the grep *is* the check, and it runs against the real `nginx.conf` on every PR plus a synthetic bad fixture that must fail (so a regression is visible at review time).

- **Why.** The host-agent (D-114) is a privileged side-channel reached only through bind-mounted files (D-120, `/srv/garda-agent/{requests,results}`). A later refactor that added a generic `location / { proxy_pass ... }` fallback, a unix-socket proxy, or an `alias` into those paths could expose it by accident; a two-year-later contributor adding a `/debug` block will not read the D-114 memo on the way. Encode the lesson in CI, not in docs (pstack:principle-encode-lessons-in-structure).
- **A legitimate new upstream** (a future Grafana reverse-proxy via nginx, for instance) extends the allowlist in `check-nginx-upstreams.sh` in the same PR. That is a feature, not a bug.
- **Scope.** This is PR 1 of 4 for TAQ-10 (production TLS). PRs 2–4 land the previous-leaf rollback slot, the leaf-rotation systemd timer, and the runbook; each gets its own DECISIONS entry. Architect brief at `~/.orca/bots/architect/memory/garda-secure-tls.md` §5.2 PR 1 (lines 617–632) and §2.1 "Host-agent socket compatibility" (lines 180–184).
- **References.** `infra/scripts/check-nginx-upstreams.sh`, `.github/workflows/ci-infra.yml` (*validate-nginx* job), `infra/nginx/nginx.conf:63-85` (the four upstreams today).
- **Related.** D-114 (host-agent architecture), D-120 (host-agent IPC file layout; shared pinned-GID bind mounts), D-034 (deployment model: one box per site).
