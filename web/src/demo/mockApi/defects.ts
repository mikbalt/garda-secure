/**
 * Demo API: defect reports.
 */
import { iso } from '../world'
import { byId, now, on, w } from './core'

on('GET', '/defects', ({ query }) => w.defects.filter((d) => d.site_id === query.site_id && (!query.status || d.status === query.status)).map((d) => ({ ...d, flags: d.flags ?? [] })))
on('PUT', '/defects/:id/status', ({ params, body }) => Object.assign(byId(w.defects, params.id), { status: body.status, updated_at: iso(now()) }))
