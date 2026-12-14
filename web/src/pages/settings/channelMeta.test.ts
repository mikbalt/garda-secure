import { describe, expect, it } from 'vitest'
import { EVENT_META, EVENT_ORDER } from './channelMeta'

describe('daily anchor rules (TAQ-22)', () => {
  it('is described and ordered like the other events', () => {
    expect(EVENT_ORDER).toContain('chain_anchor')
    expect(EVENT_META.chain_anchor).toBeDefined()
  })
})
