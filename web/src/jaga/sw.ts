import { idbStore } from './idb'
import { sendOutboxItem } from '../api/resources/phone'
import { flush } from './outbox'
import { DATA_CACHE, SHELL_CACHE } from './pwa'

/**
 * The guard phone's service worker (D-196), scope /jaga/, built by
 * vite.sw.config.ts to /jaga/sw.js. It keeps the app shell so /jaga/ opens
 * offline, keeps the last answer of today's routes and checkpoints and of
 * the guard's own roster entry (the offline PIN check), and sends the outbox
 * on Background Sync. Writes always go to the network.
 */

// The service worker types are not in the DOM lib this project compiles with.
interface ExtendableEvent {
  waitUntil(p: Promise<unknown>): void
}
interface FetchEvent extends ExtendableEvent {
  request: Request
  respondWith(r: Promise<Response>): void
}
interface SyncEvent extends ExtendableEvent {
  tag: string
}
const sw = self as unknown as {
  location: URL
  clients: { claim(): Promise<void> }
  skipWaiting(): Promise<void>
  addEventListener(type: 'install' | 'activate', fn: (e: ExtendableEvent) => void): void
  addEventListener(type: 'fetch', fn: (e: FetchEvent) => void): void
  addEventListener(type: 'sync', fn: (e: SyncEvent) => void): void
}

// The API is at /api/v1 behind nginx (D-196).
const DATA_PATHS = ['/api/v1/device/routes', '/api/v1/device/roster']
const SHELL_PATHS = ['/jaga/', '/config.js', '/theme-init.js']

/** The shell and the static assets jaga.html names (the WASM QR decoder is cached on first use). */
async function precache() {
  const cache = await caches.open(SHELL_CACHE)
  await cache.addAll(SHELL_PATHS)
  const html = (await (await cache.match('/jaga/'))?.text()) ?? ''
  await cache.addAll([...new Set(html.match(/\/assets\/[\w.-]+/g) ?? [])])
}

/** The network's answer (kept when OK); the kept copy only when the network fails. */
async function networkFirst(req: Request, cacheName: string, key: string): Promise<Response> {
  const cache = await caches.open(cacheName)
  try {
    // eslint-disable-next-line no-restricted-syntax -- the worker forwards the page's own request
    const res = await fetch(req)
    if (res.ok) await cache.put(key, res.clone())
    return res
  } catch (e) {
    const hit = await cache.match(key)
    if (hit) return hit
    throw e
  }
}

/** Hashed assets never change. */
async function cacheFirst(req: Request): Promise<Response> {
  const cache = await caches.open(SHELL_CACHE)
  const hit = await cache.match(req)
  if (hit) return hit
  // eslint-disable-next-line no-restricted-syntax -- the worker forwards the page's own request
  const res = await fetch(req)
  if (res.ok) await cache.put(req, res.clone())
  return res
}

sw.addEventListener('install', (e) => e.waitUntil(precache().then(() => sw.skipWaiting())))
sw.addEventListener('activate', (e) => e.waitUntil(sw.clients.claim()))
sw.addEventListener('fetch', (e) => {
  const url = new URL(e.request.url)
  if (e.request.method !== 'GET' || url.origin !== sw.location.origin) return
  if (DATA_PATHS.includes(url.pathname)) e.respondWith(networkFirst(e.request, DATA_CACHE, url.pathname))
  else if (e.request.mode === 'navigate' && url.pathname.startsWith('/jaga/')) e.respondWith(networkFirst(e.request, SHELL_CACHE, '/jaga/'))
  else if (SHELL_PATHS.includes(url.pathname)) e.respondWith(networkFirst(e.request, SHELL_CACHE, url.pathname))
  else if (url.pathname.startsWith('/assets/')) e.respondWith(cacheFirst(e.request))
})
sw.addEventListener('sync', (e) => {
  if (e.tag === 'outbox') e.waitUntil(flush(idbStore, sendOutboxItem, true))
})
