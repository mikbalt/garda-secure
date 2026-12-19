/**
 * Demo API: photo URLs by kind and role.
 */
import { HttpError, hasRole, on } from './core'
import { photoUrl } from './domain'

on('GET', '/media/url', ({ query }) => {
  const kind = (query.key ?? '').split('/')[2]
  const allowed: Record<string, string[]> = {
    selfie: ['admin', 'supervisor', 'hr'],
    visitor: ['admin', 'supervisor'],
    defect: ['admin', 'supervisor'],
    incident: ['admin', 'supervisor', 'client-readonly'],
    checkpoint: ['admin', 'supervisor', 'client-readonly'],
    floorplan: ['admin', 'supervisor', 'hr', 'client-readonly'],
  }
  if (allowed[kind] && !hasRole(...allowed[kind])) throw new HttpError(403, 'media_forbidden', 'your role may not view this photo')
  return { key: query.key, uploaded: true, url: photoUrl(query.key ?? '') }
})
