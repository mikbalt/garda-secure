import { describe, expect, it } from 'vitest'
import { storedSiteConfig } from '../lib/siteConfig'
import { seedWorld } from './world'

describe('seedWorld', () => {
  it('gives every demo site a positive scan radius', () => {
    const sites = seedWorld().sites
    expect(sites.length).toBeGreaterThan(0)
    for (const s of sites) expect(storedSiteConfig(s)?.scan_radius_m, s.name).toBeGreaterThan(0)
  })
})
