import '@testing-library/jest-dom/vitest'
import { afterEach } from 'vitest'
import { cleanup } from '@testing-library/react'

// Vitest keeps Node's performance (process clock) but jsdom stamps animation frames
// from window creation, so recharts' frame timing ran seconds late (TAQ-137).
const jsdomRequestAnimationFrame = globalThis.requestAnimationFrame
globalThis.requestAnimationFrame = (callback) => jsdomRequestAnimationFrame(() => callback(performance.now()))

afterEach(() => {
  cleanup()
  try {
    window.localStorage.clear()
  } catch {
    /* ignore */
  }
})
