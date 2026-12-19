/**
 * Shared state and helpers of the demo API: the in-memory world (kept in
 * sessionStorage), the route table the resource files register on, HTTP
 * error shapes, role checks and site-local date ranges.
 */
import { getUserRoles } from '../../keycloak'
import { emptyWorld, seedWorld, wib, type DemoWorld } from '../world'
import { seedPatrolDemo } from '../patrolDemo'

const STORE_KEY = 'sp.demo.world'
const MODE_KEY = 'sp.demo.mode'

export type DemoMode = 'sample' | 'empty'

function load(): DemoWorld {
  try {
    const raw = sessionStorage.getItem(STORE_KEY)
    // Older saved worlds lack newer collections: fill them in.
    if (raw) return { ...emptyWorld(), ...(JSON.parse(raw) as Partial<DemoWorld>) } as DemoWorld
  } catch {
    /* fall through */
  }
  return demoMode() === 'empty' ? emptyWorld() : seedWorld()
}

export const w: DemoWorld = load()
/** Floor plans, schedules, signed QR codes and amendments of the sample data (D-037/38/43/48). */
if (demoMode() === 'sample') seedPatrolDemo(w)

export function persist() {
  try {
    sessionStorage.setItem(STORE_KEY, JSON.stringify(w))
  } catch {
    /* storage full or blocked — keep in memory */
  }
}

export function demoMode(): DemoMode {
  try {
    return (localStorage.getItem(MODE_KEY) as DemoMode) || 'sample'
  } catch {
    return 'sample'
  }
}

/** Resets the demo data, optionally switching between sample and empty. */
export function resetDemo(mode: DemoMode = demoMode()) {
  try {
    localStorage.setItem(MODE_KEY, mode)
    sessionStorage.removeItem(STORE_KEY)
    localStorage.removeItem('sp.site')
  } catch {
    /* ignore */
  }
  window.location.reload()
}

// ── HTTP helpers ─────────────────────────────────────────────────────────────

export class HttpError {
  constructor(public status: number, public code: string, public msg: string, public field?: string) {}
}
/** A page of a paged list: the body is `rows`, `X-Total-Count` is `total`. */
export class Paged {
  constructor(public rows: unknown[], public total: number) {}
}
/** A body with an explicit status (e.g. 200 instead of 201 for an idempotent create). */
export class WithStatus {
  constructor(public status: number, public data: unknown) {}
}
export const notFound = () => new HttpError(404, 'not_found', 'not found')
export const bad = (code: string, msg: string) => new HttpError(400, code, msg)

/** Role checks like the API (docs/api.md), using the demo role. */
export const hasRole = (...roles: string[]) => getUserRoles().some((r) => roles.includes(r))
export function requireRoles(...roles: string[]) {
  if (!hasRole(...roles)) throw new HttpError(403, 'forbidden', 'forbidden')
}
export function requirePlatform() {
  if (!hasRole('platform-admin')) throw new HttpError(403, 'platform_admin_required', 'platform-admin role required')
}

export type Params = Record<string, string | undefined>
export type Body = Record<string, unknown>
type Handler = (p: { params: Params; query: Params; body: Body }) => unknown

export const routes: { method: string; re: RegExp; keys: string[]; fn: Handler }[] = []
export function on(method: string, path: string, fn: Handler) {
  const keys: string[] = []
  const re = new RegExp('^' + path.replace(/:(\w+)/g, (_, k: string) => (keys.push(k), '([^/]+)')) + '/?$')
  routes.push({ method, re, keys, fn })
}

export const now = () => new Date()
export const byId = <T extends { id: string }>(list: T[], id?: string) => {
  const v = list.find((x) => x.id === id)
  if (!v) throw notFound()
  return v
}
export const siteOf = (q: Params) => byId(w.sites, q.site_id)
export const guardName = (id: string) => w.guards.find((g) => g.id === id)?.name ?? '—'

/** [from, to) for site-local dates (WIB in the demo). */
export function dayRange(date?: string): [Date, Date] {
  const start = date ? new Date(Date.parse(date + 'T00:00:00+07:00')) : wib(0, 0)
  return [start, new Date(start.getTime() + 86_400_000)]
}
export function dateRange(from?: string, to?: string): [Date, Date] {
  return [dayRange(from)[0], dayRange(to)[1]]
}
export function monthRange(month?: string): [Date, Date] {
  const m = month ?? new Date(Date.now() + 7 * 3600_000).toISOString().slice(0, 7)
  const [y, mo] = m.split('-').map(Number)
  return [new Date(Date.UTC(y, mo - 1, 1) - 7 * 3600_000), new Date(Date.UTC(y, mo, 1) - 7 * 3600_000)]
}
export const inRange = (t: string | undefined, [a, b]: [Date, Date]) => !!t && Date.parse(t) >= a.getTime() && Date.parse(t) < b.getTime()

export const rangeMs = ([a, b]: [Date, Date]): [number, number] => [a.getTime(), b.getTime()]
