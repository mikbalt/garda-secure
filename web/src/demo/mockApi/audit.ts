/**
 * Demo API: the audit log (admin).
 */
import { on, requireRoles, w } from './core'

on('GET', '/audit', ({ query }) => {
  requireRoles('admin')
  const from = query.from ? Date.parse(query.from) : -Infinity
  const to = query.to ? Date.parse(query.to) : Infinity
  const limit = Math.min(Math.max(Number(query.limit) || 100, 1), 500)
  const offset = Math.max(Number(query.offset) || 0, 0)
  const actor = (query.actor ?? '').toLowerCase()
  const rt = query.resource_type ?? ''
  const rows = [...w.audit]
    .filter((a) => {
      const at = Date.parse(a.created_at)
      if (at < from || at > to) return false
      if (actor && !(a.actor ?? '').toLowerCase().includes(actor) && a.guard_id !== query.actor) return false
      if (rt && !(a.resource_type === rt || a.resource_type?.startsWith(`${rt}.`))) return false
      return true
    })
    .sort((a, b) => b.created_at.localeCompare(a.created_at))
  return { rows: rows.slice(offset, offset + limit), limit, offset, has_more: rows.length > offset + limit }
})
