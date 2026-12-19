---
status: Accepted
date: 2026-12-14
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-132 - Tailwind 4 on the web build; CSS entry imports `tailwindcss`, Vite plugin replaces PostCSS wiring ([TAQ-40](https://linear.app/taqyudin/issue/TAQ-40))
- Status: accepted 2026-12-14.

Tailwind 3.4.19 → 4.3.5 on `web/`. `web/src/index.css` now starts with `@import 'tailwindcss';` plus `@config '../tailwind.config.ts';`, and `web/vite.config.ts` loads the new `@tailwindcss/vite` plugin; `web/postcss.config.js` is deleted and `autoprefixer` + `postcss` are removed from `web/package.json`. The existing TypeScript config (custom `gray`/`primary`/`ink`/`paper` scales, status pairs, `@tailwindcss/plugin` that injects the flip variables under `:root, .keep-light` and `:root.dark`) is kept as-is and reached through the `@config` directive — no CSS-first rewrite of the token layer this round.

- **Why `@config` over a CSS-first rewrite.** The JS config carries a runtime `plugin()` call that generates ~110 CSS variables for every Tailwind palette the app flips in dark mode (`FLIP` × `SHADES`). Expressing the same mapping in `@theme` plus `@layer base` would mean either hand-writing the variables (lossy, drift-prone against `tailwindcss/colors`) or a bespoke JS step at build time. `@config` lets the upgrade ship without touching the token system or its `src/lib/tokens.test.ts` contrast check.
- **Why `@tailwindcss/vite` over `@tailwindcss/postcss`.** The Vite project already uses the first-party plugin pattern (`@vitejs/plugin-react`); one path is simpler to reason about and lets us delete `postcss.config.js` and both dev-deps outright. Tailwind 4 includes vendor-prefixing and its own CSS pipeline, so `autoprefixer` and `postcss` have no callers left.
- **Blast radius.** `@tailwind base; @tailwind components; @tailwind utilities;` → `@import 'tailwindcss'; @config '...'`. One unit test (`src/lib/typography.test.ts`) asserted that every `@import` in `index.css` matched `@fontsource/ibm-plex-(sans|mono)/latin-\d{3}\.css`; it now filters for `@fontsource` imports before checking, so the Tailwind entry does not false-positive it. No class renames hit the app; the opacity-stop shorthand the Tailwind-4 codemod flags (`bg-primary-200/80`) is still supported. Verified: `lint`, `typecheck`, `vitest` (405 passing), `build`, `npm run e2e` (208 passing under the production CSP of `vite preview`, run locally with `PW_CHANNEL=chrome`).
- **What stayed out of this PR.** Zod 4 (not installed in this repo — the maintenance.md row is stale and will be dropped in a follow-up), Recharts 3, Flutter next-stable, Redis 8, Grafana 13: each is its own TAQ-40 sub-PR.
- **References.** `web/package.json`, `web/vite.config.ts`, `web/postcss.config.js` (deleted), `web/src/index.css`, `web/src/lib/typography.test.ts`, `docs/maintenance.md`.
- **Related.** D-091 (Node 24 LTS), D-093 (React 19), D-095 (Vite 8).
