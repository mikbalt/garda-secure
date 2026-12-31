import type { Item, Meta, Store } from './outbox'

/** The outbox in IndexedDB (D-196), shared by the page and the service worker. */

const req = <T>(r: IDBRequest<T>) =>
  new Promise<T>((resolve, reject) => {
    r.onsuccess = () => resolve(r.result)
    r.onerror = () => reject(r.error)
  })

let db: Promise<IDBDatabase> | null = null

function open(): Promise<IDBDatabase> {
  db ??= new Promise((resolve, reject) => {
    const r = indexedDB.open('garda-jaga', 1)
    r.onupgradeneeded = () => {
      r.result.createObjectStore('outbox', { keyPath: 'id' })
      r.result.createObjectStore('meta')
    }
    r.onsuccess = () => resolve(r.result)
    r.onerror = () => reject(r.error)
  })
  db.catch(() => (db = null))
  return db
}

const store = async (name: 'outbox' | 'meta', mode: IDBTransactionMode) => (await open()).transaction(name, mode).objectStore(name)

export const idbStore: Store = {
  all: async () => req<Item[]>((await store('outbox', 'readonly')).getAll()),
  put: async (item) => void (await req((await store('outbox', 'readwrite')).put(item))),
  del: async (id) => void (await req((await store('outbox', 'readwrite')).delete(id))),
  meta: async () => (await req<Meta | undefined>((await store('meta', 'readonly')).get('meta'))) ?? { refused: 0 },
  setMeta: async (m) => void (await req((await store('meta', 'readwrite')).put(m, 'meta'))),
  clear: async () => {
    const tx = (await open()).transaction(['outbox', 'meta'], 'readwrite')
    tx.objectStore('outbox').clear()
    tx.objectStore('meta').clear()
    await new Promise<void>((resolve, reject) => {
      tx.oncomplete = () => resolve()
      tx.onerror = () => reject(tx.error)
    })
  },
}
