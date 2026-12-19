---
status: Accepted
date: 2026-12-11
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-131 - Daily anchor through the TAQ-7 notification pipeline (TAQ-22)
- Status: accepted 2026-12-11.

The daily anchor copy of a site's newest signed chain head now ships through the ordinary `notification_log` outbox (D-123 / TAQ-7), not a bespoke mailer. Replaces an earlier draft that wrote one `export_audit` row per attempt and gated the rule to e-mail only.

- **What a rule looks like.** `chain_anchor` is a normal `notification_rules` row: e-mail and/or WhatsApp, like every other event. The old `400 anchor_email_only` gate is gone. The job stages through `Notifier.Stage`; `ListRecipients` already handles enabled and active flags.
- **How a row travels.** `jobs.SendAnchors` runs every ten minutes; for each active site after 06:00 site-local it reads `signed_heads` (newest row per site, bucketed by `sealed_at::date` in the site time zone — TAQ-56) and calls `Notifier.Stage` with the e-mail body (Subject + body + the parsable `-----BEGIN GARDA ANCHOR-----` block) plus a short WhatsApp `TextBody` (site name, local day the anchored record was entered, chain-head hash, the one-line `garda-verify --anchor` command). The worker's normal lane retries (10 s/30 s/2 m/10 m/30 m, then gives up) apply; a day without new signed heads re-sends the same head because the dedupe key `anchor:<site>:<date>` fences it.
- **No-seal day.** When the latest signed head is older than today in the site's zone (a day the signer did not seal), the daily message is still sent and both bodies are prefixed with a loud line that quotes the last known anchor: `No new seal today. Last anchor: <hex-hash> at <sealed_at ISO 8601 site TZ>.` (and an Indonesian equivalent). A silent skip would let an attacker who suppresses the signer also suppress the alarm. Bootstrap exception: a site that was never signed is skipped — there is no last anchor to quote. (Cross-day chain-pointer continuity is out of scope for this PR; filed as a follow-up TAQ.)
- **Audit surface.** No `export_audit` row is written for an anchor delivery; the `notification_log` row is the record of the attempt. A new install-wide `GET /audit/anchor/{site}/{yyyy-mm-dd}` returns the newest signed head of a site on that local day (`site`, `date`, `chain_head_hash`, `sealed_at`, plus the full anchor object `garda-verify` consumes). Middleware: `RequirePlatformAdmin(PlatformAdminRealms)` — platform-admin of a signer realm only.
- **Migration.** None. The earlier draft's migration 022 (widening `export_audit.kind` to include `'anchor'`) is dropped before it reaches a merged install.
- **Why.** TAQ-7 landed one outbox, one retry schedule and one metric namespace for every delivery; bespoke retries and audit rows for one event type grow a second surface to reason about (incident response, metrics, test harness). Reusing the pipeline keeps the operator's mental model flat. WhatsApp was asked for as an operator-facing follow-up to TAQ-22; without the rule-channel gate, "email AND WhatsApp" is one more rule row, not a feature.
- **Trade-off.** The anchor row now gives up after ~43 minutes of normal-lane retries, instead of the 20-hour bridge the bespoke retry gave it. A sustained mail outage will lose a day's anchor rather than catch up at the next hourly retry. The scheduler re-tries the event every day at 06:00, so a lost anchor is always replaced tomorrow with the same or a newer head.
- **Related.** D-123 (TAQ-7 outbox), TAQ-56 (`signed_heads`), D-032 (`PLATFORM_ADMIN_REALMS`).
