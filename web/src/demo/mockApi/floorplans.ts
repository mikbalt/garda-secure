/**
 * Demo API: floor plans of a site (D-048).
 */
import { floorplanUrl, newId } from '../patrolDemo'
import { iso } from '../world'
import { HttpError, bad, byId, now, on, requireRoles, w } from './core'

on('GET', '/sites/:id/floorplans', ({ params }) => (w.floorplans ?? []).filter((f) => f.site_id === params.id).map((f) => ({ ...f, url: floorplanUrl(f) })))
on('POST', '/sites/:id/floorplans', ({ params, body }) => {
  requireRoles('admin')
  const site = byId(w.sites, params.id)
  const form = body as unknown as { get?: (k: string) => unknown }
  const file = form.get?.('file') as File | null | undefined
  const name = String(form.get?.('name') ?? '').trim()
  if (!file || typeof file !== 'object') throw bad('file_required', 'file is required')
  if (!['image/jpeg', 'image/png', 'image/webp'].includes(file.type)) throw bad('invalid_file_type', 'only JPEG, PNG or WebP')
  if (file.size > 10 * 1024 * 1024) throw bad('file_too_large', 'file is larger than 10 MB')
  if (!name) throw bad('name_required', 'name is required')
  if ((w.floorplans ?? []).filter((f) => f.site_id === site.id).length >= 20) throw new HttpError(409, 'too_many_floorplans', 'a site can have at most 20 floor plans')
  const id = newId()
  const ext = file.type === 'image/png' ? 'png' : file.type === 'image/webp' ? 'webp' : 'jpg'
  const f = { id, site_id: site.id, name, object_key: `sites/${site.id}/floorplan/${id}.${ext}`, content_type: file.type, width: 1200, height: 800, size_bytes: file.size, created_by: 'demo/admin', created_at: iso(now()) }
  ;(w.floorplans ??= []).push(f)
  return { ...f, url: floorplanUrl(f) }
})
on('DELETE', '/sites/:id/floorplans/:floorplanId', ({ params }) => {
  requireRoles('admin')
  if (w.routes.some((r) => r.site_id === params.id && r.checkpoints.some((c) => c.floorplan_id === params.floorplanId))) {
    throw new HttpError(409, 'floorplan_in_use', 'checkpoints are placed on this floor plan; move them first')
  }
  byId(w.floorplans ?? [], params.floorplanId)
  w.floorplans = (w.floorplans ?? []).filter((f) => f.id !== params.floorplanId)
  return null
})
