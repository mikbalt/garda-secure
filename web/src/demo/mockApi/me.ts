/**
 * Demo API: `GET /me` of the demo principal.
 */
import { demoMe, visibleSites } from '../mockPeople'
import { hasRole, on, w } from './core'

on('GET', '/me', () => {
  const org = hasRole('client-readonly') && w.clients?.find((c) => c.id === visibleSites(w.sites)[0]?.client_org_id)
  const brand = org && (org.brand_name || org.brand_primary_hex || org.brand_logo_url)
    ? { name: org.brand_name ?? org.name, primary_hex: org.brand_primary_hex, logo_url: org.brand_logo_url }
    : undefined
  return { ...demoMe(w.sites), branding_enabled: true, brand }
})
