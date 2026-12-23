import { useCallback, useEffect, useRef, useState, type ButtonHTMLAttributes, type ReactNode } from 'react'
import { useI18n } from '../i18n/context'
import { PAIR_ERROR_CODES } from '../i18n/errors.pair'
import type { Key } from '../i18n/en'
import { buttonClass, type ButtonSize, type ButtonVariant } from '../components/ui/styles'
import { PhoneError, phoneApi, setGuardToken } from '../api/resources/phone'
import { deviceLabel, installId, readPaired, readPatrol, writePaired, writePatrol, type Paired, type Patrol } from './store'
import { QrScanner } from './QrScanner'

/**
 * The guard's own phone (D-196): /pair/<code> pairs it, /jaga/ is the app.
 * The app opens with the guard's PIN (again after 15 minutes in the
 * background) and offers patrol and SOS only; SOS works from the PIN screen.
 * It imports nothing of the dashboard's API client or icon set, so the page
 * loads without keycloak-js.
 */

const RELOCK_AFTER_MS = 15 * 60_000

type T = (key: Key, vars?: Record<string, string | number>) => string

/** Text for a failed request: offline, or the API error code's translation. */
function failText(e: unknown, t: T, lang: 'id' | 'en'): string {
  if (!(e instanceof PhoneError)) return t('jaga.err.generic')
  if (e.status === 0) return t('jaga.err.offline')
  if (e.code && PAIR_ERROR_CODES[e.code]) return PAIR_ERROR_CODES[e.code][lang]
  if (e.code === 'guard_not_allowed') return t('jaga.err.guard')
  return t('jaga.err.generic')
}

function Button({ variant, size, className = '', type = 'button', ...rest }: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: ButtonVariant; size?: ButtonSize }) {
  return <button type={type} className={buttonClass(variant, size, className)} {...rest} />
}

function Screen({ children }: { children: ReactNode }) {
  return <main className="mx-auto flex min-h-dvh max-w-md flex-col gap-5 p-5">{children}</main>
}

function Alert({ children, tone = 'info' }: { children: ReactNode; tone?: 'info' | 'error' }) {
  const cls = tone === 'error' ? 'border-red-200 bg-red-50 text-red-800' : 'border-gray-200 bg-surface text-gray-800'
  return (
    <p role={tone === 'error' ? 'alert' : 'status'} className={`rounded-xl border p-3 text-sm ${cls}`}>
      {children}
    </p>
  )
}

// ── /pair/<code> ─────────────────────────────────────────────────────────────

type Enrollment = { state?: string; kind?: string } & Partial<Paired>

export function PairPage({ code }: { code: string }) {
  const { t, lang } = useI18n()
  const [waiting, setWaiting] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const dead = useRef(false)

  // The page never scans on load (link previews, D-194): only the button POSTs.
  const redeem = useCallback(async () => {
    try {
      const r = await phoneApi<Enrollment>('POST', '/pair/redeem', { code, install_id: installId(), client: 'phone', label: deviceLabel() })
      if (r.kind === 'phone' && r.guard && r.site) {
        writePaired({ guard: r.guard, site: r.site })
        writePatrol(null)
        window.location.replace('/jaga/')
        return
      }
      setError(null)
      setWaiting(true)
    } catch (e) {
      // Offline, rate limited or a server hiccup: keep waiting. Anything else ends the pairing.
      const retry = e instanceof PhoneError && (e.status === 0 || e.status === 429 || e.status >= 500)
      if (!retry) {
        dead.current = true
        setWaiting(false)
      }
      setError(failText(e, t, lang))
    }
  }, [code, t, lang])

  useEffect(() => {
    if (!waiting) return
    const id = window.setInterval(() => {
      if (!dead.current) void redeem()
    }, 2000)
    return () => window.clearInterval(id)
  }, [waiting, redeem])

  return (
    <Screen>
      <h1 className="text-xl font-semibold text-gray-900">{t('jaga.pair.title')}</h1>
      {!code ? (
        <Alert tone="error">{t('jaga.pair.badLink')}</Alert>
      ) : waiting ? (
        <div className="space-y-2" role="status">
          <p className="text-lg font-semibold text-gray-900">{t('jaga.pair.waiting')}</p>
          <p className="text-sm text-gray-600">{t('jaga.pair.waitingHint')}</p>
        </div>
      ) : (
        <>
          <p className="text-sm text-gray-700">{t('jaga.pair.body')}</p>
          {!dead.current && (
            <Button
              size="lg"
              disabled={busy}
              onClick={async () => {
                setBusy(true)
                await redeem()
                setBusy(false)
              }}
            >
              {t('jaga.pair.button')}
            </Button>
          )}
        </>
      )}
      {error && <Alert tone="error">{error}</Alert>}
    </Screen>
  )
}

// ── /jaga/ ───────────────────────────────────────────────────────────────────

interface Checkpoint {
  id: string
  name: string
}
interface Route {
  id: string
  name: string
  checkpoints: Checkpoint[]
}

export function Jaga() {
  const { t, lang } = useI18n()
  const [paired, setPaired] = useState<Paired | null>(readPaired)
  const [unlocked, setUnlocked] = useState(false)
  const [revoked, setRevoked] = useState<string | null>(null)
  const [sosMsg, setSosMsg] = useState<string | null>(null)

  const lock = useCallback(() => {
    setGuardToken('')
    setUnlocked(false)
  }, [])

  // Lock again after 15 minutes in the background.
  useEffect(() => {
    let hiddenAt = 0
    const onVis = () => {
      if (document.visibilityState === 'hidden') hiddenAt = Date.now()
      else if (hiddenAt && Date.now() - hiddenAt >= RELOCK_AFTER_MS) lock()
    }
    document.addEventListener('visibilitychange', onVis)
    return () => document.removeEventListener('visibilitychange', onVis)
  }, [lock])

  /** Runs a request; an unpaired phone ends the app, a bad guard token locks it. */
  const call = useCallback(
    async <R,>(method: string, path: string, body?: unknown): Promise<R> => {
      try {
        return await phoneApi<R>(method, path, body)
      } catch (e) {
        if (e instanceof PhoneError && e.code === 'phone_revoked') {
          writePaired(null)
          writePatrol(null)
          setRevoked(typeof e.body.reason === 'string' ? e.body.reason : 'supervisor')
        } else if (e instanceof PhoneError && (e.status === 401 || e.code === 'guard_token_invalid')) {
          if (e.status === 401 && e.code === 'unauthorized') {
            writePaired(null)
            setPaired(null)
          }
          lock()
        }
        throw e
      }
    },
    [lock]
  )

  const sos = async () => {
    if (!window.confirm(t('jaga.sosConfirm'))) return
    try {
      await call('POST', '/sos', { id: crypto.randomUUID(), fired_at: new Date().toISOString() })
      setSosMsg(t('jaga.sosSent'))
    } catch (e) {
      setSosMsg(failText(e, t, lang))
    }
  }

  if (revoked) {
    const key = (['supervisor', 'replaced', 'guard_deactivated'].includes(revoked) ? `jaga.revoked.${revoked}` : 'jaga.revoked.supervisor') as Key
    return (
      <Screen>
        <h1 className="text-xl font-semibold text-gray-900">{t(key)}</h1>
        <p className="text-sm text-gray-700">{t('jaga.revoked.hint')}</p>
      </Screen>
    )
  }
  if (!paired) {
    return (
      <Screen>
        <h1 className="text-xl font-semibold text-gray-900">{t('jaga.title')}</h1>
        <Alert>{t('jaga.unpaired')}</Alert>
      </Screen>
    )
  }

  return (
    <Screen>
      <header className="flex items-center justify-between gap-3">
        <div className="min-w-0">
          <h1 className="truncate text-lg font-semibold text-gray-900">{paired.guard.name}</h1>
          <p className="truncate text-sm text-gray-600">{paired.site.name}</p>
        </div>
        {unlocked && (
          <Button variant="secondary" size="sm" onClick={lock}>
            {t('jaga.lock')}
          </Button>
        )}
      </header>
      <Button variant="danger" size="lg" onClick={sos} className="w-full !h-16 !text-xl">
        {t('jaga.sos')}
      </Button>
      {sosMsg && <Alert>{sosMsg}</Alert>}
      {unlocked ? <PatrolPanel call={call} /> : <PinGate guardId={paired.guard.id} call={call} onOpen={() => setUnlocked(true)} />}
    </Screen>
  )
}

type Call = <R>(method: string, path: string, body?: unknown) => Promise<R>

function PinGate({ guardId, call, onOpen }: { guardId: string; call: Call; onOpen: () => void }) {
  const { t, lang } = useI18n()
  const [pin, setPin] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const submit = async () => {
    setBusy(true)
    setError(null)
    try {
      const r = await call<{ token: string }>('POST', '/device/guard-sessions', { guard_id: guardId, pin })
      setGuardToken(r.token)
      onOpen()
    } catch (e) {
      const p = e instanceof PhoneError ? e : null
      setError(
        p?.code === 'invalid_pin'
          ? t('jaga.pin.wrong', { n: Number(p.body.attempts_left ?? 0) })
          : p?.code === 'pin_locked'
            ? t('jaga.pin.locked')
            : p?.code === 'pin_not_set'
              ? t('jaga.pin.notSet')
              : failText(e, t, lang)
      )
    } finally {
      setPin('')
      setBusy(false)
    }
  }

  return (
    <form
      className="space-y-3"
      onSubmit={(e) => {
        e.preventDefault()
        if (pin) void submit()
      }}
    >
      <h2 className="text-base font-semibold text-gray-900">{t('jaga.pin.title')}</h2>
      <label className="block text-sm font-medium text-gray-700" htmlFor="jaga-pin">
        {t('jaga.pin.label')}
      </label>
      <input
        id="jaga-pin"
        type="password"
        inputMode="numeric"
        autoComplete="off"
        maxLength={64}
        value={pin}
        onChange={(e) => setPin(e.target.value)}
        className="w-full rounded-xl border border-gray-300 bg-surface px-4 py-3 text-2xl tracking-widest"
      />
      {error && <Alert tone="error">{error}</Alert>}
      <Button type="submit" size="lg" className="w-full" disabled={busy || !pin}>
        {t('jaga.pin.open')}
      </Button>
    </form>
  )
}

function PatrolPanel({ call }: { call: Call }) {
  const { t, lang } = useI18n()
  const [routes, setRoutes] = useState<Route[] | null>(null)
  const [patrol, setPatrol] = useState<Patrol | null>(readPatrol)
  const [scanning, setScanning] = useState(false)
  const [msg, setMsg] = useState<{ text: string; error?: boolean } | null>(null)
  const busy = useRef(false)

  useEffect(() => {
    call<Route[]>('GET', '/device/routes').then(setRoutes, (e) => setMsg({ text: failText(e, t, lang), error: true }))
  }, [call, t, lang])

  const save = (p: Patrol | null) => {
    writePatrol(p)
    setPatrol(p)
  }
  const run = async (fn: () => Promise<void>) => {
    if (busy.current) return
    busy.current = true
    setMsg(null)
    try {
      await fn()
    } catch (e) {
      // A QR that is no checkpoint of this route, or a patrol that ended elsewhere.
      const scan = e instanceof PhoneError && [400, 404, 409].includes(e.status) && e.code !== 'guard_not_allowed'
      setMsg({ text: scan ? t('jaga.err.scan') : failText(e, t, lang), error: true })
    } finally {
      busy.current = false
    }
  }

  const start = (route: Route) =>
    run(async () => {
      const s = await call<{ id: string }>('POST', '/patrol/sessions', { id: crypto.randomUUID(), route_id: route.id, started_at: new Date().toISOString() })
      save({ session: s.id, route: route.id, scanned: [] })
    })
  const scanned = (text: string) =>
    run(async () => {
      if (!patrol) return
      setScanning(false)
      const r = await call<{ checkpoint_id: string }>('POST', `/patrol/sessions/${patrol.session}/scans`, {
        id: crypto.randomUUID(),
        qr_payload: text,
        method: 'qr',
        scanned_at: new Date().toISOString(),
      })
      const route = routes?.find((x) => x.id === patrol.route)
      const name = route?.checkpoints.find((c) => c.id === r.checkpoint_id)?.name ?? ''
      save({ ...patrol, scanned: [...new Set([...patrol.scanned, r.checkpoint_id])] })
      setMsg({ text: t('jaga.scanOk', { name }) })
    })
  const end = () =>
    run(async () => {
      if (!patrol) return
      await call('POST', `/patrol/sessions/${patrol.session}/end`, { ended_at: new Date().toISOString() })
      save(null)
      setMsg({ text: t('jaga.ended') })
    })

  const route = patrol && routes?.find((r) => r.id === patrol.route)
  return (
    <section className="space-y-3">
      {msg && <Alert tone={msg.error ? 'error' : 'info'}>{msg.text}</Alert>}
      {patrol ? (
        <>
          <h2 className="text-base font-semibold text-gray-900">{route?.name ?? ''}</h2>
          <ul className="space-y-1">
            {route?.checkpoints.map((c) => (
              <li key={c.id} className="flex justify-between rounded-lg border border-gray-200 px-3 py-2 text-sm">
                <span>{c.name}</span>
                {patrol.scanned.includes(c.id) && <span className="font-medium text-emerald-700">{t('jaga.scanned')}</span>}
              </li>
            ))}
          </ul>
          {scanning ? (
            <>
              <QrScanner onResult={scanned} onUnsupported={() => setMsg({ text: t('jaga.noCamera'), error: true })} />
              <Button variant="secondary" className="w-full" onClick={() => setScanning(false)}>
                {t('jaga.scanStop')}
              </Button>
            </>
          ) : (
            <Button size="lg" className="w-full" onClick={() => setScanning(true)}>
              {t('jaga.scan')}
            </Button>
          )}
          <Button variant="secondary" className="w-full" onClick={end}>
            {t('jaga.end')}
          </Button>
        </>
      ) : (
        <>
          <h2 className="text-base font-semibold text-gray-900">{t('jaga.routes')}</h2>
          {routes?.length === 0 && <Alert>{t('jaga.noRoutes')}</Alert>}
          {routes?.map((r) => (
            <Button key={r.id} variant="secondary" size="lg" className="w-full justify-between" onClick={() => start(r)}>
              <span>{r.name}</span>
              <span>{t('jaga.start')}</span>
            </Button>
          ))}
        </>
      )}
    </section>
  )
}
