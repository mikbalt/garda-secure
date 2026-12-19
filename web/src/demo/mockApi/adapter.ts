/**
 * The axios adapter of demo mode: matches a request to a registered route,
 * applies the client-user view, paging and file exports, and audits writes.
 */
import type { AxiosAdapter, AxiosInstance, AxiosResponse, InternalAxiosRequestConfig } from 'axios'
import type { AuditRow } from '../../types'
import { getUserRoles } from '../../keycloak'
import { csvBlob, pdfBlob, xlsxBlob } from '../files'
import { iso, uid } from '../world'
import { HttpError, Paged, WithStatus, bad, hasRole, now, persist, routes, w, type Body, type Params } from './core'

/** Rows + columns of a JSON answer for CSV / XLSX exports. */
function table(data: unknown): { columns: string[]; rows: unknown[][] } {
  const list = (Array.isArray(data) ? data : ((data as { rows?: unknown[] })?.rows ?? [])) as Record<string, unknown>[]
  const columns = Array.from(new Set(list.flatMap((r) => Object.keys(r)))).filter((k) => !['photo_object_keys', 'selfie_object_key', 'photo_object_key'].includes(k))
  return { columns, rows: list.map((r) => columns.map((k) => r[k])) }
}

/** Keys the API blanks for client users (D-141, handler/client_view.go); left out here, so exports have no column. */
const VENDOR_ONLY = [
  'flags', 'scan_flags', 'flagged_scans', 'device_id', 'override_reason', 'needs_review', 'selfie_object_key', 'amended_by', 'created_by',
  'keycloak_realm', 'client_id', 'sos_alerts_unacknowledged', 'open_defects', 'attendance_pending_review',
]
function forRole(v: unknown): unknown {
  if (hasRole('admin', 'supervisor', 'hr') || !hasRole('client-readonly')) return v
  if (v instanceof Paged) return new Paged(v.rows.map(forRole), v.total)
  if (Array.isArray(v)) return v.map(forRole)
  if (!v || typeof v !== 'object' || Object.getPrototypeOf(v) !== Object.prototype) return v
  return Object.fromEntries(
    Object.entries(v)
      .filter(([k]) => !VENDOR_ONLY.includes(k) && !(k === 'reason' && 'amended_by' in v))
      .map(([k, x]) => [k, k === 'config_json' ? { language: (x as { language?: string })?.language } : forRole(x)])
  )
}

/** Paged lists (D-045): default page size per path. */
const PAGED: [RegExp, number, number][] = [
  [/^\/incidents\/?$/, 1000, 1000],
  [/^\/reports\/incidents\/?$/, 1000, 1000],
  [/^\/sos\/?$/, 200, 500],
  [/^\/defects\/?$/, 500, 1000],
  [/^\/visitors\/?$/, 1000, 1000],
]
const EXPORT_MAX = { csv: 50_000, xlsx: 50_000, pdf: 2_000 }

const adapter: AxiosAdapter = async (cfg: InternalAxiosRequestConfig) => {
  await new Promise((r) => setTimeout(r, 120 + Math.random() * 180)) // feel like a network
  const method = (cfg.method ?? 'get').toUpperCase()
  const path = (cfg.url ?? '').split('?')[0]
  const query = Object.fromEntries(Object.entries(cfg.params ?? {}).map(([k, v]) => [k, v == null ? undefined : String(v)])) as Params
  const body = typeof cfg.data === 'string' && cfg.data ? (JSON.parse(cfg.data) as Body) : ((cfg.data as Body) ?? {})
  const respond = (status: number, data: unknown, headers: Record<string, string> = {}): AxiosResponse =>
    ({ data, status, statusText: String(status), headers, config: cfg, request: {} }) as AxiosResponse

  for (const r of routes) {
    if (r.method !== method) continue
    const m = r.re.exec(path)
    if (!m) continue
    const params = Object.fromEntries(r.keys.map((k, i) => [k, decodeURIComponent(m[i + 1])]))
    try {
      const data = forRole(r.fn({ params, query, body }))
      if (method !== 'GET') {
        recordAudit(method, path, params, body)
        persist()
      }
      if (data instanceof Blob) {
        const { __file, __headers } = data as Blob & { __file?: string; __headers?: Record<string, string> }
        const file = __file ?? `demo${path.replace(/\//g, '-')}`
        return respond(200, data, { 'content-type': data.type, 'content-disposition': `attachment; filename="${file}"`, ...__headers })
      }
      if (query.format && query.format !== 'json') {
        // Exports (D-045): csv | xlsx on every report, pdf on the incident log only.
        const format = query.format as keyof typeof EXPORT_MAX
        const pdfOk = /^\/reports\/incidents\/?$/.test(path)
        if (!(format in EXPORT_MAX) || (format === 'pdf' && !pdfOk)) throw bad('invalid_format', pdfOk ? 'format must be csv, xlsx or pdf' : 'format must be csv or xlsx')
        const { columns, rows } = table(data)
        if (rows.length > EXPORT_MAX[format]) {
          throw bad('export_too_large', `the export has ${rows.length} rows; the limit for ${format} is ${EXPORT_MAX[format]} — narrow the date range or filters`)
        }
        const base = `demo${path.replace(/\//g, '-')}${query.from ? `-${query.from}` : query.month ? `-${query.month}` : ''}`
        const title = path.split('/').filter(Boolean).join(' ')
        const blob =
          format === 'xlsx'
            ? xlsxBlob(title, columns, rows, Object.entries(query).filter(([k, v]) => k !== 'format' && v) as [string, string][])
            : format === 'pdf'
              ? pdfBlob(`GARDA - ${title}`, rows.map((r) => r.map((v) => (v == null ? '' : String(v))).slice(0, 6).join(' | ')))
              : csvBlob(columns, rows)
        return respond(200, blob, { 'content-type': blob.type, 'content-disposition': `attachment; filename="${base}.${format}"` })
      }
      if (data instanceof WithStatus) return respond(data.status, data.data)
      if (data instanceof Paged) {
        return respond(200, data.rows, { 'x-total-count': String(data.total) })
      }
      if (Array.isArray(data)) {
        const paged = PAGED.find(([re]) => re.test(path))
        if (paged) {
          const [, def, max] = paged
          const limit = query.limit === undefined ? def : Number(query.limit)
          const offset = query.offset === undefined ? 0 : Number(query.offset)
          if (!Number.isInteger(limit) || limit < 1 || limit > max) throw bad('invalid_limit', `limit must be 1–${max}`)
          if (!Number.isInteger(offset) || offset < 0) throw bad('invalid_offset', 'offset must be ≥ 0')
          const page = data.slice(offset, offset + limit)
          return respond(200, page, { 'x-total-count': String(data.length), ...(offset + page.length < data.length ? { 'x-truncated': 'true' } : {}) })
        }
        return respond(200, data, { 'x-total-count': String(data.length) })
      }
      return respond(method === 'POST' && data !== null ? 201 : data === null ? 204 : 200, data)
    } catch (e) {
      if (e instanceof HttpError) {
        const extra = (e as HttpError & { reason?: string }).reason
        const err = Object.assign(new Error(e.msg), {
          isAxiosError: true,
          config: cfg,
          response: respond(e.status, { error: e.msg, code: e.code, ...(e.field ? { field: e.field } : {}), ...(extra ? { reason: extra } : {}) }),
        })
        throw err
      }
      throw e
    }
  }
  const err = Object.assign(new Error('demo: no handler'), { isAxiosError: true, config: cfg, response: respond(404, { error: `Demo mode has no handler for ${method} ${path}`, code: 'not_found' }) })
  throw err
}

const SECRET_KEYS = ['password', 'token', 'secret', 'pin', 'id_number']

function redact(v: unknown): unknown {
  if (Array.isArray(v)) return v.map(redact)
  if (v && typeof v === 'object') {
    return Object.fromEntries(Object.entries(v as Record<string, unknown>).map(([k, x]) => [k, SECRET_KEYS.some((s) => k.toLowerCase().includes(s)) ? '[redacted]' : redact(x)]))
  }
  return v
}

/** Appends an audit row for a successful demo write (like the API's audit middleware). */
function recordAudit(method: string, path: string, params: Record<string, string>, body: Body) {
  const route = '/api/v1' + path.replace(/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/g, ':id')
  const segs = path.split('/').filter((s) => s && !/^[0-9a-f-]{36}$/.test(s))
  const roles = getUserRoles()
  const row: AuditRow = {
    id: uid(), user_id: `demo/${roles[0] ?? 'user'}`, realm: 'demo', actor: `demo.${roles[0] ?? 'user'}`, roles, action: `${method} ${route}`, method, route,
    resource_type: segs.slice(0, 2).join('.') || undefined, resource_id: Object.values(params)[0], params: Object.keys(params).length ? params : undefined,
    request_id: uid().slice(-12), summary: Object.keys(body).length ? redact(body) : undefined, ip: '127.0.0.1', user_agent: navigator.userAgent,
    status_code: method === 'POST' ? 201 : 200, created_at: iso(now()),
  }
  w.audit.push(row)
}

export function installDemoApi(client: AxiosInstance) {
  client.defaults.adapter = adapter
}
