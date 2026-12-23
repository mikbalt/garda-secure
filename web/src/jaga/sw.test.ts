import { readFileSync } from 'node:fs'
import path from 'node:path'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { DATA_CACHE, registerServiceWorker, SW_SCOPE, SW_URL } from './pwa'

const web = path.resolve(import.meta.dirname, '../..')

describe('service worker scope (D-196)', () => {
  it('registers /jaga/sw.js with scope /jaga/', async () => {
    const register = vi.fn().mockResolvedValue({})
    await registerServiceWorker({ serviceWorker: { register } } as unknown as Navigator)
    expect(register).toHaveBeenCalledWith('/jaga/sw.js', { scope: '/jaga/' })
    expect([SW_URL, SW_SCOPE]).toEqual(['/jaga/sw.js', '/jaga/'])
  })

  it('the manifest, the build and nginx agree on /jaga/', () => {
    const manifest = JSON.parse(readFileSync(path.join(web, 'public/jaga/manifest.webmanifest'), 'utf8'))
    expect([manifest.scope, manifest.start_url]).toEqual(['/jaga/', '/jaga/'])
    expect(readFileSync(path.join(web, 'vite.sw.config.ts'), 'utf8')).toContain("'jaga/sw.js'")
    // Exact match, so /jaga/sw.js is the script and not the jaga.html fallback.
    expect(readFileSync(path.join(web, 'nginx.conf'), 'utf8')).toMatch(/location = \/jaga\/sw\.js \{/)
  })
})

/** Just enough of the Cache API. */
function fakeCaches() {
  const stores = new Map<string, Map<string, Response>>()
  const key = (r: RequestInfo | URL) => new URL(typeof r === 'string' ? r : r instanceof URL ? r.href : r.url, 'https://garda.test').pathname
  const open = async (name: string) => {
    const m = stores.get(name) ?? new Map<string, Response>()
    stores.set(name, m)
    return {
      match: async (r: RequestInfo) => m.get(key(r))?.clone(),
      put: async (r: RequestInfo, res: Response) => void m.set(key(r), res),
      addAll: async () => undefined,
    }
  }
  return { stores, open, delete: async (n: string) => stores.delete(n) }
}

describe('service worker cache (D-196): today’s routes and checkpoints offline', () => {
  const handlers: Record<string, (e: unknown) => void> = {}
  const net = { up: true }
  const caches = fakeCaches()

  beforeAll(async () => {
    vi.stubGlobal('caches', caches)
    vi.stubGlobal('fetch', async (req: Request) => {
      if (!net.up) throw new TypeError('Failed to fetch')
      return new Response(JSON.stringify([{ id: 'r1', name: 'Keliling', checkpoints: [{ id: 'c1', name: 'Gerbang' }] }]), { status: 200, headers: { 'X-Url': req.url } })
    })
    vi.stubGlobal('self', {
      location: new URL('https://garda.test/jaga/sw.js'),
      clients: { claim: async () => undefined },
      skipWaiting: async () => undefined,
      addEventListener: (type: string, fn: (e: unknown) => void) => void (handlers[type] = fn),
    })
    await import('./sw')
  })

  const get = (url: string) =>
    new Promise<Response | undefined>((resolve) => {
      let answered = false
      handlers.fetch({
        request: new Request(url),
        respondWith: (p: Promise<Response>) => {
          answered = true
          p.then(resolve, () => resolve(undefined))
        },
      })
      if (!answered) resolve(undefined)
    })

  it('answers from the network while online and keeps a copy', async () => {
    net.up = true
    const r = await get('https://garda.test/api/v1/device/routes')
    expect(r?.status).toBe(200)
    expect(caches.stores.get(DATA_CACHE)?.has('/api/v1/device/routes')).toBe(true)
  })

  it('answers from the copy while offline', async () => {
    net.up = false
    const r = await get('https://garda.test/api/v1/device/routes')
    expect(await r?.json()).toEqual([{ id: 'r1', name: 'Keliling', checkpoints: [{ id: 'c1', name: 'Gerbang' }] }])
  })

  it('leaves writes and other origins alone', async () => {
    expect(await get('https://other.test/api/v1/device/routes')).toBeUndefined()
    let answered = false
    handlers.fetch({ request: new Request('https://garda.test/api/v1/sos', { method: 'POST' }), respondWith: () => (answered = true) })
    expect(answered).toBe(false)
  })
})
