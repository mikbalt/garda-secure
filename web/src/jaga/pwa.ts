/** The guard phone as an installable PWA (D-196): service worker, storage, install prompt. */

export const SW_URL = '/jaga/sw.js'
export const SW_SCOPE = '/jaga/'
/** Cache Storage of the service worker: the app shell, and today's routes plus the guard's roster entry. */
export const SHELL_CACHE = 'garda-jaga-shell'
export const DATA_CACHE = 'garda-jaga-data'

export function registerServiceWorker(nav: Navigator = navigator): Promise<unknown> {
  return nav.serviceWorker?.register(SW_URL, { scope: SW_SCOPE }).catch(() => undefined) ?? Promise.resolve()
}

/** Background Sync where the browser has it (Chrome Android): the worker sends the outbox. */
export function requestSync(): void {
  navigator.serviceWorker?.ready
    .then((r) => (r as ServiceWorkerRegistration & { sync?: { register(tag: string): Promise<void> } }).sync?.register('outbox'))
    .catch(() => undefined)
}

/** Asks Android not to evict the outbox (D-196). */
export function persistStorage(): void {
  navigator.storage?.persist?.().catch(() => undefined)
}

/** Clears what the phone keeps for its guard: the cached roster and routes. */
export async function clearDataCache(): Promise<void> {
  await globalThis.caches?.delete(DATA_CACHE).catch(() => undefined)
}

/** Chrome's install event (not in TypeScript's DOM lib). */
export interface InstallPromptEvent extends Event {
  prompt(): Promise<void>
}
