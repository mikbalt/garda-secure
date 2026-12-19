---
status: Accepted
date: 2026-12-08
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-095 - Web build on Vite 8 (TAQ-40)
- **Date:** 2026-12-08 · **Status:** Accepted
- `vite` moves to 8.4 and `@vitejs/plugin-react` to 6.3. Vitest 4.1 already
  supports Vite 8 and stays. Rolldown and Oxc replace Rollup and esbuild, so
  `allowScripts` drops esbuild.
- Vite 8 has no object form of `manualChunks`. The same three chunks (`react`,
  `charts`, `vendor`) are `build.rolldownOptions.output.codeSplitting` groups
  that match whole packages.
- CI runs `web/scripts/check-build.mjs` after the build: the libraries are in
  their chunks, `index.html` does not load `charts`, and the CSS has no media
  query range syntax.
- The browser floor does not move. `build.target` keeps what Vite 7 built for
  (Chrome/Edge 107, Firefox 104, Safari/iOS 16.0); Vite 8's default is higher
  (111, 114, 16.4). Raising it is a separate decision.
- CSS is minified by Lightning CSS.
- No API, schema or behaviour change.
