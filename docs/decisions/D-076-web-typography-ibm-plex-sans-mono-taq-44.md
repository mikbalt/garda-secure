---
status: Accepted
date: 2026-12-01
supersedes: []
superseded_by: []
amends: [D-022]
amended_by: []
---
# D-076 - Web typography: IBM Plex Sans + Mono (TAQ-44)
- **Date:** 2026-12-01 · **Status:** Accepted. Supersedes the Inter choice in the design-system entry (2026-10-09), web only (the tablet app keeps its own font).
- Body text is IBM Plex Sans (400/500/600/700), figures, IDs and timestamps use IBM Plex Mono (400/500/600) through the `.num` class. Both are self-hosted
  from `@fontsource/ibm-plex-*`, latin subset only, so they load offline from the bundle. Table cells use `tabular-nums` so columns align. Inter and the `cv11`/`ss01` features are gone.
