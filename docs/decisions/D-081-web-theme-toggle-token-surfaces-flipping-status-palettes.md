---
status: Accepted
date: 2026-12-02
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-081 - Web: theme toggle, token surfaces, flipping status palettes (TAQ-59)
- Status: accepted 2026-12-02. Web only, no API change.
- **Toggle.** `components/ThemeToggle.tsx` in the header (one icon button, visible at 360 px) cycles system, light, dark. The choice is `localStorage` `sp.theme` (`light` | `dark`; absent = follow the system), read and written through `lib/storage.ts` (try/catch, so a blocked storage just means "not remembered"). `lib/theme.ts` sets `.dark` and `color-scheme` on `<html>`, and follows the OS while the choice is "system".
- **No flash.** `public/theme-init.js` is loaded synchronously in `<head>` (a file, not an inline script, so the production CSP stays `script-src 'self'`) and sets the class before first paint. Keep it in sync with `lib/theme.ts`.
- **Surfaces are tokens.** `bg-white` became `bg-surface`; `text-white` on an ink button became `text-action-fg`; selected chips are `bg-action text-action-fg`; the danger button and critical marks use `bg-sos`. `lib/surfaces.test.ts` fails on a hard-coded white/black utility or a hex colour in `components/`, `pages/` and `bootstrap/`, except for an explicit allowlist with a reason per file (the always-dark ink shell, the red SOS banner, floor-plan markers, chart fallbacks).
- **Always-dark areas.** `.keep-light` re-declares the light tokens for an element, so the ink sidebar, demo bar, hero cards and floor-plan markers keep their light-on-ink colours in dark mode.
- **Status palettes flip.** Tailwind's own `red`, `amber`, `emerald`, `orange`, `violet`, `indigo`, `sky`, `teal`, `cyan`, `rose` and `green` now read variables (`tailwind.config.ts`): in dark, 50/100/200/300 become 950/900/800/700 and 600/700/800/900/950 become 400/300/200/100/50; 400 and 500 (dots, bars) stay. Solid fills at 600 or darker must use a token (`bg-sos`, `bg-ok`) or `keep-light`.
- **Checks.** The contrast table in `web/DESIGN.md` (enforced by `tokens.test.ts`) covers both palettes; the e2e smoke now runs axe on the admin pages with the dark theme forced (`openAs(..., 'dark')`).
- **Not done.** The status palette flip is checked by axe on the demo pages only; colours that appear only in states the demo does not reach (rare error banners, print views) were not seen in dark. Print and PDF output are unaffected (they do not use the app palette).
