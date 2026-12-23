import { useCallback, useEffect, useRef, useState, type ButtonHTMLAttributes, type ReactNode } from 'react'
import { useI18n } from '../i18n/context'
import { PAIR_ERROR_CODES } from '../i18n/errors.pair'
import type { Key } from '../i18n/en'
import { buttonClass, type ButtonSize, type ButtonVariant } from '../components/ui/styles'
import { config } from '../config'
import { PhoneError, getGuardToken, phoneApi, sendOutboxItem, setGuardToken } from '../api/resources/phone'
import { deviceLabel, installId, readPaired, readPatrol, writePaired, writePatrol, type Paired, type Patrol } from './store'
import { QrScanner } from './QrScanner'
import { idbStore } from './idb'
import { enqueue, flush, type Item } from './outbox'
import { offlinePinOk } from './pin'
import { compressPhoto } from './photo'
import { clearDataCache, persistStorage, requestSync, type InstallPromptEvent } from './pwa'

/**
 * The guard's own phone (D-196): /pair/<code> pairs it, /jaga/ is the app.
 * The app opens with the guard's PIN (again after 15 minutes in the
 * background) and offers patrol and SOS only; SOS works from the PIN screen.
 * It works offline (D-201): records go to the outbox (outbox.ts) and the
 * service worker (sw.ts) keeps the shell, the routes and the roster.
 * It imports nothing of the dashboard's API client or icon set, so the page
 * loads without keycloak-js.
 */

const RELOCK_AFTER_MS = 15 * 60_000
const OLD_PENDING_MS = 60 * 60_000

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
        // Records queued for another guard must never go out as this one.
        if (readPaired()?.guard.id !== r.guard.id) await idbStore.clear().catch(() => undefined)
        await clearDataCache()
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
  qr_code?: string | null
}
interface Route {
  id: string
  name: string
  checkpoints: Checkpoint[]
}

/** The route's checkpoint a scanned text names: signed codes carry the id (SP1:/SP2:, D-072), older ones are the printed code. */
function checkpointOf(route: Route | undefined, text: string): Checkpoint | undefined {
  const id = /^SP[12]:([0-9a-fA-F-]{36}):/.exec(text)?.[1]?.toLowerCase()
  return route?.checkpoints.find((c) => (id ? c.id === id : c.qr_code === text))
}

type Queue = (items: Omit<Item, 'seq' | 'at' | 'token'>[]) => Promise<void>

/** "Pasang di layar utama": Chrome's install prompt, or the steps for Samsung Internet's menu (D-196). */
function InstallHelp() {
  const { t } = useI18n()
  const [prompt, setPrompt] = useState<InstallPromptEvent | null>(null)
  const [installed, setInstalled] = useState(() => !!window.matchMedia?.('(display-mode: standalone)').matches)
  useEffect(() => {
    const offer = (e: Event) => {
      e.preventDefault()
      setPrompt(e as InstallPromptEvent)
    }
    const done = () => setInstalled(true)
    window.addEventListener('beforeinstallprompt', offer)
    window.addEventListener('appinstalled', done)
    return () => {
      window.removeEventListener('beforeinstallprompt', offer)
      window.removeEventListener('appinstalled', done)
    }
  }, [])
  if (installed) return null
  if (prompt) {
    return (
      <Button
        variant="secondary"
        className="w-full"
        onClick={async () => {
          await prompt.prompt().catch(() => undefined)
          setPrompt(null)
        }}
      >
        {t('jaga.install.button')}
      </Button>
    )
  }
  if (!/SamsungBrowser/.test(navigator.userAgent)) return null
  return (
    <section className="rounded-xl border border-gray-200 bg-surface p-3 text-sm text-gray-800">
      <h2 className="font-semibold text-gray-900">{t('jaga.install.button')}</h2>
      <ol className="mt-2 space-y-2">
        {(['jaga.install.step1', 'jaga.install.step2'] as const).map((k, i) => (
          <li key={k} className="flex gap-3">
            <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-gray-900 font-semibold text-white">{i + 1}</span>
            <span className="pt-1">{t(k)}</span>
          </li>
        ))}
      </ol>
    </section>
  )
}

export function Jaga() {
  const { t, lang } = useI18n()
  const [paired, setPaired] = useState<Paired | null>(readPaired)
  const [unlocked, setUnlocked] = useState(false)
  const [revoked, setRevoked] = useState<{ reason: string; unsent: number } | null>(null)
  const [sosMsg, setSosMsg] = useState<string | null>(null)
  const [pending, setPending] = useState<Item[]>([])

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

  /** Revoked (D-196): send what is left (the server's grace rule decides), then clear the phone. */
  const endRevoked = useCallback(async (reason: string) => {
    let unsent = 0
    try {
      await flush(idbStore, sendOutboxItem, true)
      const [m, left] = await Promise.all([idbStore.meta(), idbStore.all()])
      unsent = m.refused + left.length
      await idbStore.clear()
    } catch {
      // No IndexedDB: nothing was queued.
    }
    await clearDataCache()
    writePaired(null)
    writePatrol(null)
    setGuardToken('')
    setRevoked({ reason, unsent })
  }, [])

  /** Sends the outbox (backoff unless forced) and shows what is still waiting. */
  const sync = useCallback(
    async (force = false) => {
      try {
        await flush(idbStore, sendOutboxItem, force)
        const [m, left] = await Promise.all([idbStore.meta(), idbStore.all()])
        if (m.revoked) return void (await endRevoked(m.revoked))
        setPending(left)
      } catch {
        // No IndexedDB: nothing was queued.
      }
    },
    [endRevoked]
  )

  /** Queues records with the guard token of this moment ("" after an offline PIN: guard_unverified) and starts sending. */
  const queue: Queue = useCallback(
    async (items) => {
      const token = getGuardToken() || null
      for (const item of items) await enqueue(idbStore, { ...item, token })
      requestSync()
      void sync(true)
    },
    [sync]
  )

  /** Runs a request; an unpaired phone ends the app, a bad guard token locks it. */
  const call = useCallback(
    async <R,>(method: string, path: string, body?: unknown): Promise<R> => {
      try {
        return await phoneApi<R>(method, path, body)
      } catch (e) {
        if (e instanceof PhoneError && e.code === 'phone_revoked') {
          void endRevoked(typeof e.body.reason === 'string' ? e.body.reason : 'supervisor')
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
    [lock, endRevoked]
  )

  // Send on open, when the signal returns and every 30 s; keep the roster
  // (offline PIN) fresh in the service worker's cache; ask to keep storage.
  useEffect(() => {
    if (!paired) return
    persistStorage()
    call('GET', '/device/roster').catch(() => undefined)
    const tick = () => void sync()
    const online = () => void sync(true)
    tick()
    window.addEventListener('online', online)
    const id = window.setInterval(tick, 30_000)
    return () => {
      window.removeEventListener('online', online)
      window.clearInterval(id)
    }
  }, [paired, call, sync])

  const sos = async () => {
    if (!window.confirm(t('jaga.sosConfirm'))) return
    const id = crypto.randomUUID()
    const body = { id, fired_at: new Date().toISOString() }
    try {
      await queue([{ id, sos: true, url: config.apiUrl + '/sos', body }])
      await sync(true)
      setSosMsg((await idbStore.all()).some((i) => i.id === id) ? t('jaga.sosQueued') : t('jaga.sosSent'))
    } catch {
      // No outbox on this browser: send it directly.
      try {
        await call('POST', '/sos', body)
        setSosMsg(t('jaga.sosSent'))
      } catch (e) {
        setSosMsg(failText(e, t, lang))
      }
    }
  }

  if (revoked) {
    const key = (['supervisor', 'replaced', 'guard_deactivated'].includes(revoked.reason) ? `jaga.revoked.${revoked.reason}` : 'jaga.revoked.supervisor') as Key
    return (
      <Screen>
        <h1 className="text-xl font-semibold text-gray-900">{t(key)}</h1>
        <p className="text-sm text-gray-700">{revoked.unsent ? t('jaga.revoked.unsent', { n: revoked.unsent }) : t('jaga.revoked.allSent')}</p>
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
      {pending.length > 0 && <Alert>{t('jaga.pending', { n: pending.length })}</Alert>}
      {pending.some((i) => Date.now() - i.at > OLD_PENDING_MS) && <Alert tone="error">{t('jaga.pendingOld')}</Alert>}
      <InstallHelp />
      {unlocked ? (
        <PatrolPanel call={call} queue={queue} siteId={paired.site.id} />
      ) : (
        <PinGate guardId={paired.guard.id} call={call} onOpen={() => setUnlocked(true)} />
      )}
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
      call('GET', '/device/roster').catch(() => undefined)
    } catch (e) {
      const p = e instanceof PhoneError ? e : null
      if (p?.status === 0) {
        // No signal: the guard's own bcrypt hash, kept by the service worker
        // (D-196). Records then carry no guard token: guard_unverified.
        const roster = await phoneApi<{ guards?: { id: string; pin_hash?: string | null }[] }>('GET', '/device/roster').catch(() => null)
        const hash = roster?.guards?.find((g) => g.id === guardId)?.pin_hash
        if (hash && (await offlinePinOk(hash, pin))) {
          setGuardToken('')
          onOpen()
        } else {
          setError(hash ? t('jaga.pin.wrongOffline') : t('jaga.pin.noOffline'))
        }
        return
      }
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

function PatrolPanel({ call, queue, siteId }: { call: Call; queue: Queue; siteId: string }) {
  const { t, lang } = useI18n()
  const [routes, setRoutes] = useState<Route[] | null>(null)
  const [patrol, setPatrol] = useState<Patrol | null>(readPatrol)
  const [scanning, setScanning] = useState(false)
  const [picking, setPicking] = useState(false)
  const [msg, setMsg] = useState<{ text: string; error?: boolean } | null>(null)
  const busy = useRef(false)
  const file = useRef<HTMLInputElement>(null)
  const pick = useRef<Checkpoint | null>(null)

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
      setMsg({ text: failText(e, t, lang), error: true })
    } finally {
      busy.current = false
    }
  }

  const route = patrol ? routes?.find((r) => r.id === patrol.route) : undefined
  const scansUrl = patrol ? `${config.apiUrl}/patrol/sessions/${patrol.session}/scans` : ''
  const recorded = (p: Patrol, cp: Checkpoint) => {
    save({ ...p, scanned: [...new Set([...p.scanned, cp.id])] })
    setMsg({ text: t('jaga.scanOk', { name: cp.name }) })
  }

  // Every action is queued with its client id and sent when there is a signal.
  const start = (r: Route) =>
    run(async () => {
      const id = crypto.randomUUID()
      await queue([{ id, url: config.apiUrl + '/patrol/sessions', body: { id, route_id: r.id, started_at: new Date().toISOString() } }])
      save({ session: id, route: r.id, scanned: [] })
    })
  const scanned = (text: string) =>
    run(async () => {
      if (!patrol) return
      setScanning(false)
      const cp = checkpointOf(route, text)
      if (!cp) return setMsg({ text: t('jaga.err.scan'), error: true })
      const id = crypto.randomUUID()
      await queue([{ id, url: scansUrl, body: { id, qr_payload: text, method: 'qr', scanned_at: new Date().toISOString() } }])
      recorded(patrol, cp)
    })
  // A damaged QR (D-196): a manual scan naming the photo's key, then the photo (at most 150 KB).
  const photographed = (cp: Checkpoint, f: File) =>
    run(async () => {
      if (!patrol) return
      const photo = await compressPhoto(f).catch(() => null)
      if (!photo) return setMsg({ text: t('jaga.photoFail'), error: true })
      const id = crypto.randomUUID()
      const photoId = crypto.randomUUID()
      const key = `sites/${siteId}/checkpoint/${photoId}.jpg`
      await queue([
        { id, url: scansUrl, body: { id, checkpoint_id: cp.id, method: 'manual', photo_object_key: key, scanned_at: new Date().toISOString() } },
        { id: photoId, url: config.apiUrl + '/media', photo },
      ])
      recorded(patrol, cp)
    })
  const end = () =>
    run(async () => {
      if (!patrol) return
      await queue([{ id: crypto.randomUUID(), url: `${config.apiUrl}/patrol/sessions/${patrol.session}/end`, body: { ended_at: new Date().toISOString() } }])
      save(null)
      setMsg({ text: t('jaga.ended') })
    })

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
          <input
            ref={file}
            type="file"
            accept="image/*"
            capture="environment"
            className="hidden"
            onChange={(e) => {
              const f = e.target.files?.[0]
              e.target.value = ''
              if (f && pick.current) photographed(pick.current, f)
            }}
          />
          {picking ? (
            <div className="space-y-2">
              <p className="text-sm text-gray-700">{t('jaga.photoPick')}</p>
              {route?.checkpoints
                .filter((c) => !patrol.scanned.includes(c.id))
                .map((c) => (
                  <Button
                    key={c.id}
                    variant="secondary"
                    className="w-full"
                    onClick={() => {
                      pick.current = c
                      setPicking(false)
                      file.current?.click()
                    }}
                  >
                    {c.name}
                  </Button>
                ))}
            </div>
          ) : (
            <Button variant="secondary" className="w-full" onClick={() => setPicking(true)}>
              {t('jaga.photo')}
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
