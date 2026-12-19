---
status: Accepted
date: 2026-12-16
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-106 - Web: Night Watch · Graphite brand (v1.1) as a per-route example on Today and Patrol
- Status: Accepted 2026-12-16; supersedes TAQ-42 paper/ink spec for surfaces in the Graphite lane.
- **Palette ratified (2026-12-16, TAQ-42).** The shipped Graphite light-theme values are accepted (`.theme-graphite` in `web/src/index.css`, `BukuColors.graphiteLight` in `mobile/lib/theme/app_theme.dart`):
  - Headings: Archivo.
  - `sos` (critical): `#D92D30`.
  - `danger`: `#A4191F`.
  - `overdue-bg` (overdue tint): `#FAE6D8`.
- **Brand.** The brand moves to "Night Watch · Graphite" v1.1 (design repo `garda-design`: `brand.html`, `garda-tokens.css`): gray neutrals from the logo's Garda Slate `#353F51` with the blue pulled back, no accent colour (white on dark / graphite on light marks active and live), colour only for status, red `#D92D30` with white text for the SOS "Acknowledge", every corner sharp, a 55 degree cut on the one filled main action, Archivo for UI and headings, IBM Plex Mono for figures.
- **Example scope, not a full switch.** `src/lib/graphite.ts` lists the routes that use it (`/`, `/patrol`); `useGraphite()` in the Layout puts `theme-graphite` on `<html>` on those routes, so modals and popovers follow. `.theme-graphite` and `.dark .theme-graphite` in `src/index.css` re-declare the same token names as Buku Jaga, so components need no class changes; every other page keeps Buku Jaga. `tokens.test.ts` checks both Graphite themes against the same contrast table.
- **Shape and type.** Tailwind `borderRadius` and the `ink-*` shell colours read CSS variables (`--r-*`, `--ink-*`) whose defaults are the old values; Graphite sets the radii to 0 and the shell to graphite. Archivo is self-hosted as one latin variable file (`src/assets/fonts`, OFL), loaded by `@font-face`, used only inside `.theme-graphite`; the Plex-only import rule (TAQ-44) is unchanged.
- **Page details.** On Graphite routes: the sidebar shows the GARDA wordmark (`public/brand/garda-wordmark-frost.png`, from the brand repo) and a white active bar; each open SOS is a card docked above the page, built the same as the brand prototype: siren tile with a pulsing ring, "SOS · site", who and when, a running timer ("belum ditanggapi"), sound/notification icon buttons on the first card, an outlined "Buka peta" and the red cut-corner Acknowledge; its background is a red fade from the left over the 55 degree cut texture (an SVG tile). That fade is the one gradient in the app: `flat.test.tsx` and `tokens.test.ts` now allow it only inside `.sos-graphite`, and Buku Jaga pages keep the flat banner (TAQ-47); checkpoint progress is the Patrol Line (55 degree parallelogram nodes, on-time neutral, late/overdue/missed in status colours, the next checkpoint outlined); avatars use one neutral tone.
- **Today is compact.** For busy admins the page carries less text: a one-line title ("Hari ini" + date; no greeting, the site is in the picker), the setup step and the push hint as one-line strips with outlined buttons (the SOS Acknowledge stays the only filled button), action rows on one line, totals without their explanatory sentence, patrol cards as name · route, the Patrol Line and "3/6 · next", on-duty rows as name, clock-in time and status, recent incidents as type · location and severity, and a shorter weekly chart.
- **Next.** Roll out page by page by adding routes to `GRAPHITE_ROUTES`; when all pages are in, fold the Graphite values into `:root`/`.dark`, remove the scope and update `web/DESIGN.md`.
