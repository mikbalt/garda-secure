---
status: Accepted
date: 2026-12-20
supersedes: []
superseded_by: []
amends: [D-144]
amended_by: []
---
# D-162 - The realm outbox gauge is set by the device_health job (amends D-144)
- **Status.** accepted (2026-12-20).
- **Context.** D-144 recomputed `sp_device_outbox_pending_sum{realm}` on every stored beacon with an aggregate over
  the realm's active tablets. That is one realm-wide query per beacon for a gauge scraped every 15-60 s, the value
  went stale when a realm's tablets stopped beaconing, and its realm came from `sites.keycloak_realm` while the
  device health job uses `devices.keycloak_realm`.
- **Decision.** The 5-minute `device_health` job (`CheckDeviceHealth`, worker) sets the gauge from the active device
  list it already loads: it resets the gauge, then sets the sum of each realm's latest beacons. A realm with no active
  tablet left disappears. The gauge runs with or without Web Push. It is exposed by the **worker** (`job="worker"`),
  no longer the API. Realm is the device's realm (`devices.keycloak_realm`), for both this gauge and
  `sp_device_beacons_total{realm}`, which stays in the beacon handler.
- **Consequences.** The gauge lags a beacon by up to 5 minutes. Dashboards or alerts on this gauge must not filter on
  `job="api"`. The rest of D-144 stands.
