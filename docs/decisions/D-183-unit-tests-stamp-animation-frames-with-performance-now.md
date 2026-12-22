---
status: Accepted
date: 2026-12-22
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-183 - Unit tests stamp animation frames with performance.now()
- **Status.** accepted (2026-12-22, TAQ-137). Test setup only; no app or API change.
- **Context.** Vitest's jsdom environment keeps Node's `performance`, which counts from process start,
  while jsdom stamps `requestAnimationFrame` callbacks from window creation. recharts schedules each
  animation step as "rAF stamp minus `performance.now()` >= delay", so every step waited the extra
  worker-start-to-window offset. That offset grows under load, and `WeeklyChart.test.tsx` hit its 5 s
  test timeout in full-suite runs.
- **Decision.** `web/src/test/setup.ts` wraps jsdom's `requestAnimationFrame` so callbacks get
  `performance.now()`. Tests that time against rAF now see one clock. No retries or longer timeouts.
- **Test.** `web/src/test/setup.test.ts` asserts a frame stamp falls between two `performance.now()`
  readings.
