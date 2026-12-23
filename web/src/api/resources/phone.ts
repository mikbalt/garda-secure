import { config } from '../../config'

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

/** Sets the guard token from the PIN check ("" locks the app). */
export function setGuardToken(t: string): void {
  guardToken = t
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
