---
status: Accepted
date: 2026-12-10
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-122 - Tablet: Night Desk layout on lock/PIN, home and patrol running
- Status: accepted 2026-12-10.

Builds on D-121 (Graphite palette, Archivo, sharp corners). D-121 changed colour, shape and type but kept the old layouts, so the change was hard to see. The three screens a guard uses most now follow the "Night Desk" components of the design system (garda-design `index.html` / `brand.html`).

- **Always dark.** These three screens (and the patrol flow they open) use Graphite dark whatever the device setting: `GraphiteScope(alwaysDark: true)`. The design system is dark-first and most rounds are at night. Trade-off: no light version in bright daylight on these screens; revisit if guards report glare.
- **Kit.** `mobile/lib/theme/night_desk.dart`: Cut Tag (parallelogram label), status badge (square dot + tint), number tile, cut texture (55 degree hairlines on the header band), notch marker, header clock, and a full-size Patrol Line (`PatrolLineBig`) with numbered, named and timed nodes.
- **Lock/PIN.** Textured header with the wordmark and a big mono clock; extended Archivo headline; flat guard tiles with mono employee IDs, the selected one raised with a light edge; six square PIN cells; square mono keypad with the cut-corner OK.
- **Home.** Textured header (guard, verified badge, clock, sync, lock); the live round as a hero with LIVE tag, Patrol Line, next checkpoint and the one cut-corner action; shift / checkpoints / send-queue number tiles; today's ledger with mono times, notch markers and QR/manual tags; report actions as tiles; SOS in a dark rail. Open SOS alerts show as the design system's red banner with a big mono time.
- **Patrol running.** LIVE tag in a dark app bar; progress card with a big mono count and the labelled Patrol Line; next-checkpoint card with a light (red when overdue) edge, a big extended name, a status badge and the cut-corner "Pindai QR"; checkpoint rows with mono numbers, slanted nodes and status badges.
- **Kept.** Behaviour, all i18n (four new keys `nd.*` in both languages), 56 dp touch targets and the 64 dp SOS / scan buttons. Tests updated for the always-dark palette and `PatrolLineBig`.
- **Screenshots.** `mobile/docs/before-after/night-desk/` (tablet and phone, before = current app, after = Night Desk).
