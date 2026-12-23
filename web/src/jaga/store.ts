// What the phone keeps in localStorage: its install id and who it is paired for.
const KEY = { install: 'garda.jaga.install', paired: 'garda.jaga.paired', patrol: 'garda.jaga.patrol' }

export interface Paired {
  guard: { id: string; name: string }
  site: { id: string; name: string; time_zone: string }
}

/** The 128-bit install id (D-194), made once per browser. */
export function installId(): string {
  let id = localStorage.getItem(KEY.install) ?? ''
  if (!/^[0-9a-f]{32}$/.test(id)) {
    id = Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join('')
    localStorage.setItem(KEY.install, id)
  }
  return id
}

export function readPaired(): Paired | null {
  try {
    const p = JSON.parse(localStorage.getItem(KEY.paired) ?? 'null') as Paired | null
    return p?.guard?.id && p.site?.id ? p : null
  } catch {
    return null
  }
}

export function writePaired(p: Paired | null): void {
  if (p) localStorage.setItem(KEY.paired, JSON.stringify(p))
  else localStorage.removeItem(KEY.paired)
}

/** The running patrol, so a reload continues it: session id, route id, scanned checkpoint ids. */
export interface Patrol {
  session: string
  route: string
  scanned: string[]
}

export function readPatrol(): Patrol | null {
  try {
    return JSON.parse(localStorage.getItem(KEY.patrol) ?? 'null') as Patrol | null
  } catch {
    return null
  }
}

export function writePatrol(p: Patrol | null): void {
  if (p) localStorage.setItem(KEY.patrol, JSON.stringify(p))
  else localStorage.removeItem(KEY.patrol)
}

/** "Chrome, Android 14" from the user agent; at most 60 printable characters (D-194). */
export function deviceLabel(ua = navigator.userAgent): string {
  const browser = /SamsungBrowser/.test(ua) ? 'Samsung Internet' : /Firefox\//.test(ua) ? 'Firefox' : /Chrome\//.test(ua) ? 'Chrome' : 'Browser'
  const android = /Android (\d+)/.exec(ua)?.[1]
  return (android ? `${browser}, Android ${android}` : browser).slice(0, 60)
}
