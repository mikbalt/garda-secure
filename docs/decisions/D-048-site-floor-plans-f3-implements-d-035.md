---
status: Accepted
date: 2026-10-12
supersedes: []
superseded_by: []
amends: []
amended_by: []
---
# D-048 — Site floor plans (F3, implements D-035)
- **Date:** 2026-10-12 · **Status:** Accepted
- Admin-uploaded floor-plan images per site (write-once, max 20); checkpoints
  carry `floorplan_id` + relative `plan_x`/`plan_y` (0..1); a plan can be deleted
  only when unused. `GET /patrol/live` returns plan positions and last scan
  (fixed number of queries).
