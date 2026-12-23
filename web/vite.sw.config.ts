import { defineConfig } from 'vite'
import path from 'path'

/**
 * The guard phone's service worker (D-196): one classic script at
 * dist/jaga/sw.js, so its scope can be /jaga/. Built after the app (npm run
 * build), into the same dist.
 */
export default defineConfig({
  publicDir: false,
  build: {
    emptyOutDir: false,
    target: ['chrome107', 'edge107', 'firefox104', 'safari16', 'ios16'],
    lib: {
      entry: path.resolve(import.meta.dirname, 'src/jaga/sw.ts'),
      formats: ['iife'],
      name: 'gardaJagaSw',
      fileName: () => 'jaga/sw.js',
    },
  },
})
