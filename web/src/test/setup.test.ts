import { expect, it } from 'vitest'

// recharts times its animations as rAF stamp minus performance.now(); a skew between
// the two clocks stalls every frame (TAQ-137).
it('stamps animation frames with the performance.now() clock', async () => {
  const before = performance.now()
  const stamp = await new Promise<number>((resolve) => requestAnimationFrame(resolve))
  expect(stamp).toBeGreaterThanOrEqual(before)
  expect(stamp).toBeLessThanOrEqual(performance.now())
})
