import { config } from '../../config'
import type { Item } from '../../jaga/outbox'

/**
 * API client of the guard's phone (D-196). The session is the HttpOnly
 * cookie the server set at pairing; every request carries X-Garda-Client
 * (CSRF) and, once the PIN is checked, the guard token. No Keycloak here.
 */

export class PhoneError extends Error {
  constructor(
    readonly status: number,
    readonly code?: string,
    readonly body: Record<string, unknown> = {}
  ) {
    super(code ?? `HTTP ${status}`)
  }
}

let guardToken = ''

/** Sets the guard token from the PIN check ("" locks the app, or the PIN was checked offline). */
export function setGuardToken(t: string): void {
  guardToken = t
}

/** The guard token a record made now carries ("" = unverified). */
export function getGuardToken(): string {
  return guardToken
}

/** One request; a network failure or the 20 s timeout is status 0. */
export async function phoneApi<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { 'Content-Type': 'application/json', 'X-Garda-Client': 'phone' }
  if (guardToken) headers['X-Guard-Token'] = guardToken
  let res: Response
  try {
    res = await fetch(config.apiUrl + path, {
      method,
      headers,
      credentials: 'same-origin',
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: AbortSignal.timeout(20_000),
    })
  } catch {
    throw new PhoneError(0)
  }
  const data = (await res.json().catch(() => ({}))) as Record<string, unknown>
  if (!res.ok) throw new PhoneError(res.status, typeof data.code === 'string' ? data.code : undefined, data)
  return data as T
}

/** Sends one outbox item (outbox.ts) as the phone: its cookie, X-Garda-Client and the guard token it was made with. */
export function sendOutboxItem(item: Item): Promise<Response> {
  const headers: Record<string, string> = { 'X-Garda-Client': 'phone' }
  if (item.token) headers['X-Guard-Token'] = item.token
  let body: BodyInit | undefined
  if (item.photo) {
    const form = new FormData()
    form.append('id', item.id)
    form.append('kind', 'checkpoint')
    form.append('file', item.photo, 'photo.jpg')
    body = form
  } else if (item.body !== undefined) {
    headers['Content-Type'] = 'application/json'
    body = JSON.stringify(item.body)
  }
  return fetch(item.url, { method: 'POST', headers, body, credentials: 'same-origin', signal: AbortSignal.timeout(20_000) })
}
