import { describe, expect, it } from 'vitest'
import { enqueue, flush, type Item, type Meta, type Store } from './outbox'

/** The outbox store in memory (the app uses IndexedDB, idb.ts). */
function memStore(): Store & { items: Map<string, Item> } {
  const items = new Map<string, Item>()
  let meta: Meta = { refused: 0 }
  return {
    items,
    all: async () => [...items.values()].map((i) => ({ ...i })),
    put: async (i) => void items.set(i.id, { ...i }),
    del: async (id) => void items.delete(id),
    meta: async () => ({ ...meta }),
    setMeta: async (m) => void (meta = { ...m }),
    clear: async () => {
      items.clear()
      meta = { refused: 0 }
    },
  }
}

const json = (status: number, body: unknown = {}, headers: Record<string, string> = {}) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json', ...headers } })

/**
 * A server that stores records by client id (insert-or-get, D-157): 201 the
 * first time, 200 for a replay. `down` makes it unreachable; `lose` drops the
 * answer of the next request after storing it (a lost answer on a slow link).
 */
function server() {
  const records = new Map<string, Item>()
  const seen: string[] = []
  const s = {
    records,
    seen,
    down: false,
    lose: 0,
    reply: undefined as ((i: Item) => Response | undefined) | undefined,
    send: async (i: Item): Promise<Response> => {
      if (s.down) throw new TypeError('Failed to fetch')
      seen.push(i.id)
      const r = s.reply?.(i)
      if (r) return r
      const replay = records.has(i.id)
      if (!replay) records.set(i.id, i)
      if (s.lose > 0) {
        s.lose--
        throw new TypeError('network lost')
      }
      return json(replay ? 200 : 201, { id: i.id })
    },
  }
  return s
}

const put = (store: Store, id: string, extra: Partial<Item> = {}) => enqueue(store, { id, url: `/api/v1/x/${id}`, body: { id }, token: 'tok', ...extra })

describe('outbox (D-196, D-201)', () => {
  it('sends SOS first, then oldest first', async () => {
    const store = memStore()
    const srv = server()
    await put(store, 'start')
    await put(store, 'scan-1')
    await put(store, 'sos', { sos: true })
    await put(store, 'scan-2')
    await put(store, 'end')
    expect(await flush(store, srv.send, true)).toEqual({ left: 0 })
    expect(srv.seen).toEqual(['sos', 'start', 'scan-1', 'scan-2', 'end'])
    expect(store.items.size).toBe(0)
  })

  it('loses nothing across a reconnect and keeps the order', async () => {
    const store = memStore()
    const srv = server()
    for (const id of ['start', 'scan-1', 'scan-2', 'end']) await put(store, id)
    srv.reply = (i) => (i.id === 'scan-2' ? json(503) : undefined)
    const first = await flush(store, srv.send, true)
    expect(first.left).toBe(2)
    expect(first.retryIn).toBe(5000)
    expect([...store.items.keys()]).toEqual(['scan-2', 'end'])

    srv.reply = undefined
    srv.down = true
    const offline = await flush(store, srv.send, true)
    expect(offline.left).toBe(2)
    expect(offline.retryIn).toBe(10_000) // backs off: 5 s, 10 s, ... up to 5 min

    srv.down = false
    expect(await flush(store, srv.send, true)).toEqual({ left: 0 })
    expect([...srv.records.keys()]).toEqual(['start', 'scan-1', 'scan-2', 'end'])
  })

  it('does not double-submit when an answer is lost: the replay carries the same client id', async () => {
    const store = memStore()
    const srv = server()
    await put(store, 'scan-1')
    await put(store, 'scan-2')
    srv.lose = 1 // scan-1 is stored, its answer never arrives
    expect((await flush(store, srv.send, true)).left).toBe(2)
    expect(await flush(store, srv.send, true)).toEqual({ left: 0 })
    expect(srv.seen).toEqual(['scan-1', 'scan-1', 'scan-2'])
    expect(srv.records.size).toBe(2)
  })

  it('honours Retry-After on 429', async () => {
    const store = memStore()
    const srv = server()
    await put(store, 'scan-1')
    srv.reply = () => json(429, { code: 'rate_limited' }, { 'Retry-After': '42' })
    expect(await flush(store, srv.send, true)).toEqual({ left: 1, retryIn: 42_000 })
  })

  it('waits out the backoff unless forced', async () => {
    const store = memStore()
    const srv = server()
    await put(store, 'scan-1')
    srv.down = true
    await flush(store, srv.send, true)
    srv.down = false
    expect((await flush(store, srv.send)).left).toBe(1)
    expect(srv.records.size).toBe(0)
    expect(await flush(store, srv.send, true)).toEqual({ left: 0 })
  })

  it('a revoked phone still sends what the grace rule accepts, counts what it refuses, then reports the revocation', async () => {
    const store = memStore()
    const srv = server()
    await put(store, 'scan-before')
    await put(store, 'scan-after')
    await put(store, 'end-before')
    srv.reply = (i) => (i.id === 'scan-after' ? json(401, { code: 'phone_revoked', reason: 'replaced' }) : undefined)
    expect(await flush(store, srv.send, true)).toEqual({ left: 0 })
    expect([...srv.records.keys()]).toEqual(['scan-before', 'end-before'])
    expect(await store.meta()).toEqual({ refused: 1, revoked: 'replaced' })
  })

  it('a stale guard token is dropped and the record is resent unverified', async () => {
    const store = memStore()
    const srv = server()
    await put(store, 'scan-1')
    srv.reply = (i) => (i.token ? json(403, { code: 'guard_token_invalid' }) : undefined)
    expect(await flush(store, srv.send, true)).toEqual({ left: 0 })
    expect(srv.records.get('scan-1')?.token).toBeNull()
  })

  it('an expired session keeps the records for later', async () => {
    const store = memStore()
    const srv = server()
    await put(store, 'scan-1')
    srv.reply = () => json(401, { code: 'unauthorized' })
    expect((await flush(store, srv.send, true)).left).toBe(1)
    expect(store.items.size).toBe(1)
  })
})
