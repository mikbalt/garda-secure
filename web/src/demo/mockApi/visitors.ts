/**
 * Demo API: visitor logs; the full ID number is read audited (D-046).
 */
import { visitorReadAudit } from '../mockPeople'
import { byId, dateRange, inRange, on, persist, requireRoles, w } from './core'
import { photoUrl } from './domain'

function mask(v?: string | null) {
  if (!v) return v
  return v.length > 8 ? v.slice(0, 4) + '*'.repeat(v.length - 8) + v.slice(-4) : '*'.repeat(Math.max(0, v.length - 2)) + v.slice(-2)
}

on('GET', '/visitors', ({ query }) =>
  w.visitors.filter((v) => v.site_id === query.site_id && inRange(v.entry_at, dateRange(query.from, query.to))).map((v) => ({ ...v, flags: v.flags ?? [], id_number: mask(v.id_number) })),
)
on('GET', '/visitors/:id', ({ params }) => {
  requireRoles('admin', 'supervisor')
  const v = byId(w.visitors, params.id)
  w.audit.push(visitorReadAudit(v.id)) // reading the full ID number is audited (D-046)
  persist()
  return { visitor: { ...v, flags: v.flags ?? [] }, photos: v.photo_object_key ? [{ key: v.photo_object_key, uploaded: true, url: photoUrl(v.photo_object_key) }] : [] }
})
