/**
 * Demo API: incidents, their PDF and amendments (F7).
 */
import { pdfBlob } from '../files'
import { iso, uid, type DemoWorld } from '../world'
import { bad, byId, dateRange, guardName, inRange, now, on, w } from './core'
import { effective, photoUrl } from './domain'

on('GET', '/incidents', ({ query }) =>
  w.incidents
    .map(effective)
    .filter((i) => i.site_id === query.site_id && (!query.type || i.type === query.type) && (!query.severity || i.severity === query.severity) && (!query.status || i.status === query.status) && (!query.from || inRange(i.occurred_at, dateRange(query.from, query.to))))
    .sort((a, b) => b.occurred_at.localeCompare(a.occurred_at)),
)
on('GET', '/incidents/:id', ({ params }) => {
  const i = effective(byId(w.incidents, params.id))
  return { incident: i, guard_name: guardName(i.guard_id), amendments: w.amendments.filter((a) => a.incident_id === i.id), photos: (i.photo_object_keys ?? []).map((key) => ({ key, uploaded: true, url: photoUrl(key) })) }
})
on('GET', '/incidents/:id/pdf', ({ params }) => {
  const i = effective(byId(w.incidents, params.id)) as DemoWorld['incidents'][0] & Record<string, unknown>
  const site = w.sites.find((x) => x.id === i.site_id)
  const lines = [
    `Site: ${site?.name ?? ''}`, `Occurred: ${i.occurred_at}`, `Category: ${i.type}`, `Severity: ${i.severity}`, `Status: ${i.status}`,
    `Location: ${i.location ?? '-'}`, `Reported by: ${guardName(i.guard_id)}`, `GPS: ${i.gps_lat != null ? `${i.gps_lat}, ${i.gps_lng}` : 'not recorded'}`, '',
    'Description:', ...(String(i.description ?? '-').match(/.{1,95}(\s|$)/g) ?? []),
    ...(i.amended ? ['', 'Amended after filing (originals):', ...['type', 'severity', 'location', 'description'].filter((k) => i[`original_${k}`] != null).map((k) => `  ${k}: ${String(i[`original_${k}`]).slice(0, 90)}`)] : []),
    '', `Photos: ${(i.photo_object_keys ?? []).length}`,
  ]
  return Object.assign(pdfBlob(`Incident report - ${i.type}`, lines), { __file: `incident-${i.id}.pdf` })
})

on('PUT', '/incidents/:id/status', ({ params, body }) => Object.assign(byId(w.incidents, params.id), { status: body.status, updated_at: iso(now()) }))
on('POST', '/incidents/:id/amendments', ({ params, body }) => {
  if (!String(body.reason ?? '').trim()) throw bad('reason_required', 'a reason is required')
  const a = { id: uid(), incident_id: params.id!, changes: body.changes as Record<string, string>, reason: String(body.reason), amended_by: 'demo/supervisor', created_at: iso(now()) }
  w.amendments.push(a)
  return a
})
