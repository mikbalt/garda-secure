---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-166 - The generic rate limiters never refuse an SOS
- **Status.** accepted (2026-12-22).
- **Context.** `POST /sos` ran behind the `/api/v1` group's per-IP auth-failure limiter and per-principal write
  limiter. A tablet behind a NAT shared with a client that kept failing authentication, or a tablet that had spent its
  write budget on a sync burst, got 429 on its SOS before the handler and its own per-tablet SOS limit ran (TAQ-126).
- **Decision.** Both generic limiters take a list of exempt POST paths; the API passes `/api/v1/sos`. The auth-failure
  limiter never refuses an exempt POST but still counts its 401s against the IP. The write limiter neither refuses
  nor counts it. Authentication is unchanged: an SOS without a valid token is 401. The SOS's own limit (new alerts
  per tablet, `RATE_LIMIT_SOS_PER_MIN`, retries of a known `id` never limited) stays in the handler.
- **Consequences.** Only `POST /api/v1/sos` itself is exempt; `/sos/:id/acknowledge` and every other route keep both
  limits. A client may make unthrottled token guesses against `POST /sos`; RS256 signatures make that useless.
