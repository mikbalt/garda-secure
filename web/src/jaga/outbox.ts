/**
 * The guard phone's outbox (D-196, D-201). Every patrol record and SOS is
 * queued here with its client UUID (D-006) and sent in order: SOS first,
 * then oldest first. The server's insert-or-get on the client id (D-157)
 * makes every resend safe. The page and the service worker (Background Sync)
 * run the same flush; a Web Lock keeps them from sending at once.

 */

export interface Item {
  /** The record's client id; for a photo, the media id. */
  id: string
  /** Enqueue order. */
  seq: number
  sos?: boolean
  /** Full API URL (POST). */
  url: string
  body?: unknown
  /** A checkpoint photo (multipart /media) instead of a JSON body; it is queued after its scan. */
  photo?: Blob
  /** The guard token when the record was made; null when the PIN was checked offline (guard_unverified, D-036). */
  token: string | null
  /** When it was queued (ms). */
  at: number
}

/** refused: records the server turned down for good; revoked: the phone_revoked reason. */
export interface Meta {
  refused: number
  revoked?: string
}

export interface Store {
  all(): Promise<Item[]>
  put(item: Item): Promise<void>
  del(id: string): Promise<void>
  meta(): Promise<Meta>
  setMeta(m: Meta): Promise<void>
  clear(): Promise<void>
}

/** Sends one item (phone.ts sendOutboxItem); rejects when the network fails or after 20 s. */
export type Send = (item: Item) => Promise<Response>

let lastSeq = 0

export async function enqueue(store: Store, item: Omit<Item, 'seq' | 'at'>): Promise<void> {
  lastSeq = Math.max(Date.now(), lastSeq + 1)
  await store.put({ ...item, seq: lastSeq, at: Date.now() })
}

const MIN_WAIT = 5_000
const MAX_WAIT = 5 * 60_000
let failures = 0
let notBefore = 0

/**
 * Sends the queue in order until it is empty or the server cannot be
 * reached. Offline, 5xx, 429 and an expired session stop the run and back
 * off (5 s doubling to 5 min; a 429 honours Retry-After); force ignores the
 * backoff. Anything else the server refuses is dropped and counted, never
 * retried; phone_revoked (outside the grace rule) also records the reason.
 */
export async function flush(store: Store, send: Send, force = false): Promise<{ left: number; retryIn?: number }> {
  const run = async () => {
    const items = (await store.all()).sort((a, b) => Number(!!b.sos) - Number(!!a.sos) || a.seq - b.seq)
    if (!force && Date.now() < notBefore) return { left: items.length, retryIn: notBefore - Date.now() }
    for (let i = 0; i < items.length; ) {
      const item = items[i]
      const res = await send(item).catch(() => null)
      if (res?.ok) {
        await store.del(item.id)
        i++
        continue
      }
      const body = ((res && (await res.json().catch(() => null))) ?? {}) as { code?: string; reason?: string }
      if (res?.status === 403 && body.code === 'guard_token_invalid' && item.token) {
        item.token = null // resend as unverified, like the tablet
        await store.put(item)
        continue
      }
      if (!res || res.status === 429 || res.status >= 500 || (res.status === 401 && body.code !== 'phone_revoked')) {
        failures++
        const after = Number(res?.headers.get('Retry-After'))
        const wait = res?.status === 429 && after > 0 ? after * 1000 : Math.min(MIN_WAIT * 2 ** (failures - 1), MAX_WAIT)
        notBefore = Date.now() + wait
        return { left: items.length - i, retryIn: wait }
      }
      const m = await store.meta()
      await store.setMeta({ refused: m.refused + 1, revoked: body.code === 'phone_revoked' ? (body.reason ?? 'supervisor') : m.revoked })
      await store.del(item.id)
      i++
    }
    failures = 0
    notBefore = 0
    return { left: 0 }
  }
  const locks = (globalThis.navigator as Navigator | undefined)?.locks
  return locks ? locks.request('garda-outbox', run) : run()
}
