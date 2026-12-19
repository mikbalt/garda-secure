/**
 * Demo API: client companies (TAQ-25) and a site's client.
 */
import { iso, uid } from '../world'
import { HttpError, bad, byId, now, on, w } from './core'

// Client companies: the demo is a vendor install with the feature enabled.
// In place, not a copy: the UI holds these objects and sees later in-place edits.
on('GET', '/clients', () => (w.clients ?? []).map((c) => Object.assign(c, { site_count: w.sites.filter((s) => s.client_org_id === c.id).length })))
on('POST', '/clients', ({ body }) => {
  const name = String(body.name ?? '').trim()
  if (!name) throw bad('name_required', 'name is required')
  if (w.clients?.some((c) => c.name.toLowerCase() === name.toLowerCase())) throw new HttpError(409, 'client_name_taken', 'a client company with this name already exists')
  const homeRealm = body.home_realm == null ? undefined : String(body.home_realm).trim() || undefined
  const c = { id: uid(), name, home_realm: homeRealm, active: true, created_at: iso(now()), site_count: 0 }
  ;(w.clients ??= []).push(c)
  return c
})
on('PUT', '/clients/:id', ({ params, body }) => {
  const c = byId((w.clients ??= []), params.id)
  const name = String(body.name ?? '').trim()
  if (!name) throw bad('name_required', 'name is required')
  if (w.clients.some((x) => x.id !== c.id && x.name.toLowerCase() === name.toLowerCase())) throw new HttpError(409, 'client_name_taken', 'a client company with this name already exists')
  c.name = name
  return c
})
on('PUT', '/clients/:id/brand', ({ params, body }) => {
  const c = byId((w.clients ??= []), params.id)
  const form = body as unknown as FormData
  const color = String(form.get('brand_primary_hex') ?? '')
  if (color && !/^#[0-9A-Fa-f]{6}$/.test(color)) throw bad('invalid_brand_color', 'brand_primary_hex must look like #1A2B3C')
  c.brand_name = String(form.get('brand_name') ?? '') || undefined
  c.brand_primary_hex = color || undefined
  // The demo keeps no files: every uploaded logo becomes this sample.
  if (form.get('logo')) c.brand_logo_url = `data:image/svg+xml,${encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 60 24"><rect width="60" height="24" fill="#fff"/><circle cx="12" cy="12" r="9" fill="#0f766e"/><path d="M26 12h28" stroke="#0f766e" stroke-width="6"/></svg>')}`
  else if (form.get('remove_logo')) c.brand_logo_url = undefined
  return c
})
on('PATCH', '/clients/:id/deactivate', ({ params }) => {
  const c = byId((w.clients ??= []), params.id)
  const active = w.sites.filter((s) => s.client_org_id === c.id && s.active !== false)
  if (active.length > 0) throw new HttpError(409, 'client_has_active_sites', `${active.length} active location(s) remain`)
  c.active = false
  return c
})
on('PATCH', '/clients/:id/activate', ({ params }) => Object.assign(byId((w.clients ??= []), params.id), { active: true }))

on('PUT', '/sites/:id/client', ({ params, body }) => Object.assign(byId(w.sites, params.id), { client_org_id: body.client_org_id ?? undefined }))
