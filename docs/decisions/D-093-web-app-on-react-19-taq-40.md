---
status: Accepted
date: 2026-12-08
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-093 - Web app on React 19 (TAQ-40)
- **Date:** 2026-12-08 · **Status:** Accepted
- `react`, `react-dom` and their types move to 19.3. `recharts` moves to 2.15.4,
  because 2.12.7 does not accept React 19. Recharts 3 is a separate upgrade.
- `overrides` gives recharts the `react-is` of our React version (`$react`).
  With `react-is` 18, a series wrapped in a fragment is silently not drawn.
- `vite.config.ts` lists `react-dom/client` in the `react` chunk. React 19 keeps
  the renderer in that module; without the entry it lands in the app chunk.
- `forwardRef` and `Context.Provider` stay. Both still work in React 19.
- No API, schema or behaviour change.
