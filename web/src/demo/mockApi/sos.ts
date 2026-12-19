/**
 * Demo API: SOS alerts.
 */
import { iso } from '../world'
import { byId, guardName, now, on, w } from './core'

on('GET', '/sos/active', () =>
  w.sos
    .filter((s) => !s.acknowledged_at)
    .sort((a, b) => b.fired_at.localeCompare(a.fired_at))
    .map((s) => ({ id: s.id, site_id: s.site_id, site_name: w.sites.find((x) => x.id === s.site_id)?.name ?? '—', guard_id: s.guard_id, guard_name: guardName(s.guard_id), fired_at: s.fired_at, received_at: s.received_at, gps_lat: s.gps_lat, gps_lng: s.gps_lng })),
)
on('GET', '/sos', ({ query }) => w.sos.filter((s) => s.site_id === query.site_id && (query.unack_only !== 'true' || !s.acknowledged_at)).sort((a, b) => b.fired_at.localeCompare(a.fired_at)))
on('POST', '/sos/:id/acknowledge', ({ params }) => {
  const s = byId(w.sos, params.id)
  s.acknowledged_by ??= 'demo/supervisor'
  s.acknowledged_at ??= iso(now())
  return s
})
