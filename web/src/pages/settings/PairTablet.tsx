import { useEffect, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CheckCircle2, QrCode, Smartphone, XCircle } from 'lucide-react'
import { devices, guardPhones, pairTokens, type IssuedPairToken, type PairState } from '../../api/resources/devices'
import { Badge } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { ConfirmDialog } from '../../components/ui/ConfirmDialog'
import { FormError } from '../../components/ui/Form'
import { Modal } from '../../components/ui/Modal'
import { Notice } from '../../components/ui/States'
import { useSite } from '../../context/site'
import { useI18n } from '../../i18n/context'
import { formatDateTime } from '../../lib/time'
import { errorText } from '../../i18n/errors'
import { useNow } from '../patrol/format'
import { QrImage } from '../patrol/QrSheet'
import type { Guard } from '../../types'

const DEAD: PairState[] = ['expired', 'cancelled', 'approval_expired', 'denied']

/** mm:ss until `iso`, never negative. */
function left(iso: string | undefined, now: number): string {
  const s = Math.max(0, Math.ceil(((iso ? Date.parse(iso) : now) - now) / 1000))
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
}

/**
 * Pair a tablet by QR (D-195), or with `guard` the guard's own phone (D-196):
 * the QR and the typed code with a 10-minute countdown; once a device scans,
 * its name with Setujui / Tolak and a 5-minute countdown; after Setujui,
 * "Terpasang". A guard without a PIN cannot be approved: the phone opens
 * with the PIN.
 */
function PairTabletModal({ siteId, guard, onClose }: { siteId: string; guard?: Guard; onClose: () => void }) {
  const { t, lang } = useI18n()
  const qc = useQueryClient()
  const now = useNow()
  const [token, setToken] = useState<IssuedPairToken | null>(null)
  const issue = useMutation({ mutationFn: () => pairTokens.issue(siteId, guard?.id), onSuccess: setToken })
  const started = useRef(false)
  useEffect(() => {
    if (started.current) return
    started.current = true
    issue.mutate()
  }, [issue])

  const status = useQuery({
    queryKey: pairTokens.key(token?.id ?? ''),
    queryFn: () => pairTokens.get(token!.id),
    enabled: !!token,
    refetchInterval: (q) => (q.state.data && (q.state.data.state === 'approved' || DEAD.includes(q.state.data.state)) ? false : 2000),
  })
  const state: PairState = status.data?.state ?? 'open'
  const decide = useMutation({
    mutationFn: (approve: boolean) => (approve ? pairTokens.approve(token!.id) : pairTokens.deny(token!.id)),
    onSuccess: (s) => {
      qc.setQueryData(pairTokens.key(s.id), s)
      if (s.state !== 'approved') return
      if (guard) qc.invalidateQueries({ queryKey: guardPhones.key(guard.id) })
      else qc.invalidateQueries({ queryKey: devices.key })
    },
  })

  const close = () => {
    // An open QR dies with the modal; a scanned one is decided with Tolak.
    if (token && state === 'open') pairTokens.cancel(token.id).catch(() => undefined)
    qc.invalidateQueries({ queryKey: devices.key })
    onClose()
  }
  const renew = () => {
    setToken(null)
    decide.reset()
    issue.mutate()
  }

  const noPin = !!guard && !guard.has_pin
  const phone = (key: string, vars?: Record<string, string>) => t((guard ? `pair.phone.${key}` : `pair.${key}`) as 'pair.title', { name: guard?.name ?? '', ...vars })

  const footer =
    state === 'scanned' ? (
      <>
        <Button variant="secondary" onClick={() => decide.mutate(false)} disabled={decide.isPending}>
          <XCircle className="h-4 w-4" aria-hidden="true" />
          {t('pair.deny')}
        </Button>
        <Button onClick={() => decide.mutate(true)} loading={decide.isPending && decide.variables === true} disabled={noPin}>
          <CheckCircle2 className="h-4 w-4" aria-hidden="true" />
          {t('pair.approve')}
        </Button>
      </>
    ) : state === 'approved' ? (
      <Button onClick={close}>{t('pair.done')}</Button>
    ) : (
      <>
        <Button variant="secondary" onClick={close}>
          {t('common.close')}
        </Button>
        {DEAD.includes(state) && <Button onClick={renew}>{t('pair.renew')}</Button>}
      </>
    )

  return (
    <Modal open onClose={close} title={phone('title')} footer={footer}>
      <div className="space-y-4">
        <FormError message={issue.error ? errorText(issue.error, lang) : decide.error ? errorText(decide.error, lang) : null} />
        {state === 'open' && token && (
          <div className="flex flex-col items-center gap-3 text-center">
            <QrImage value={token.url} size={240} alt={t('pair.qrAlt')} />
            <p className="font-mono text-2xl font-semibold tracking-widest text-gray-900">{token.code}</p>
            <p className="break-all font-mono text-xs text-gray-500">{token.url}</p>
            <p className="text-sm text-gray-600">{phone('howTo')}</p>
            <p role="timer" className="text-sm font-medium text-gray-900">
              {t('pair.expiresIn', { time: left(token.expires_at, now) })}
            </p>
          </div>
        )}
        {state === 'scanned' && (
          <div className="space-y-2" role="status">
            <p className="text-base font-semibold text-gray-900">{t('pair.scanned', { device: status.data?.device_label ?? '' })}</p>
            <p className="text-sm text-gray-600">{phone('scannedHint')}</p>
            {noPin && <Notice tone="warn">{t('pair.phone.noPin')}</Notice>}
            <p role="timer" className="text-sm font-medium text-gray-900">
              {t('pair.decideIn', { time: left(status.data?.approval_expires_at, now) })}
            </p>
          </div>
        )}
        {state === 'approved' && (
          <Notice>
            <strong>{t('pair.paired')}</strong> {phone('pairedHint', { device: status.data?.device_label ?? '' })}
          </Notice>
        )}
        {DEAD.includes(state) && <Notice tone="warn">{guard && state === 'denied' ? t('pair.phone.denied') : t(`pair.dead.${state}` as 'pair.dead.expired')}</Notice>}
      </div>
    </Modal>
  )
}

/** "Pasangkan tablet baru" for one site. */
export function PairTabletButton({ siteId, variant = 'primary' }: { siteId: string; variant?: 'primary' | 'secondary' }) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  return (
    <>
      <Button variant={variant} onClick={() => setOpen(true)} disabled={!siteId}>
        <QrCode className="h-4 w-4" aria-hidden="true" />
        {t('pair.button')}
      </Button>
      {open && <PairTabletModal siteId={siteId} onClose={() => setOpen(false)} />}
    </>
  )
}

/**
 * "HP satpam" for one guard (D-196): the guard's phones with "Lepas HP" for
 * the active one, and "Pasang HP baru", which opens the pairing QR.
 */
function GuardPhonesModal({ siteId, guard, onPair, onClose }: { siteId: string; guard: Guard; onPair: () => void; onClose: () => void }) {
  const { t, lang } = useI18n()
  const qc = useQueryClient()
  const { sites } = useSite()
  const tz = sites.find((s) => s.id === siteId)?.timezone ?? 'Asia/Jakarta'
  const list = useQuery({ queryKey: guardPhones.key(guard.id), queryFn: () => guardPhones.list(guard.id) })
  const [revoking, setRevoking] = useState<string | null>(null)
  const revoke = useMutation({
    mutationFn: (id: string) => guardPhones.revoke(id),
    onSuccess: () => {
      setRevoking(null)
      qc.invalidateQueries({ queryKey: guardPhones.key(guard.id) })
    },
  })
  const phones = list.data ?? []
  return (
    <>
      <Modal
        open
        onClose={onClose}
        title={t('phones.title', { name: guard.name })}
        footer={
          <Button onClick={onPair}>
            <Smartphone className="h-4 w-4" aria-hidden="true" />
            {t('phones.pair')}
          </Button>
        }
      >
        <div className="space-y-3">
          <FormError message={list.error ? errorText(list.error, lang) : null} />
          {list.isSuccess && phones.length === 0 && <p className="text-sm text-gray-600">{t('phones.none')}</p>}
          <ul className="divide-y divide-gray-100" aria-label={t('phones.title', { name: guard.name })}>
            {phones.map((p) => (
              <li key={p.id} className="flex items-center justify-between gap-3 py-2.5">
                <div className="min-w-0 text-sm">
                  <p className="font-medium text-gray-900">{p.label}</p>
                  <p className="text-gray-600">
                    {t('phones.paired', { time: formatDateTime(p.created_at, tz, lang) })}
                    {p.last_seen_at && ` · ${t('phones.seen', { time: formatDateTime(p.last_seen_at, tz, lang) })}`}
                  </p>
                </div>
                {p.revoked_at ? (
                  <Badge tone="gray">{t(`phones.revoked.${p.revoked_reason ?? 'supervisor'}` as 'phones.revoked.supervisor')}</Badge>
                ) : (
                  <span className="flex items-center gap-2">
                    <Badge tone="green">{t('phones.active')}</Badge>
                    <Button size="sm" variant="secondary" onClick={() => setRevoking(p.id)} aria-label={`${t('phones.revoke')} — ${p.label}`}>
                      {t('phones.revoke')}
                    </Button>
                  </span>
                )}
              </li>
            ))}
          </ul>
        </div>
      </Modal>
      {revoking && (
        <ConfirmDialog
          title={t('phones.revoke')}
          message={t('phones.revokeConfirm', { name: guard.name })}
          confirmLabel={t('phones.revoke')}
          onConfirm={() => revoke.mutate(revoking)}
          onClose={() => {
            setRevoking(null)
            revoke.reset()
          }}
          loading={revoke.isPending}
          error={revoke.error ? errorText(revoke.error, lang) : undefined}
        />
      )}
    </>
  )
}

/** "HP satpam" for one guard at one site (D-196): list, "Lepas HP", pair a new one. */
export function PairPhoneButton({ siteId, guard }: { siteId: string; guard: Guard }) {
  const { t } = useI18n()
  const [open, setOpen] = useState<'list' | 'pair' | null>(null)
  return (
    <>
      <Button size="sm" variant="ghost" onClick={() => setOpen('list')} aria-label={`${t('phones.button')} — ${guard.name}`} title={t('phones.button')}>
        <Smartphone className="h-3.5 w-3.5" aria-hidden="true" />
      </Button>
      {open === 'list' && <GuardPhonesModal siteId={siteId} guard={guard} onPair={() => setOpen('pair')} onClose={() => setOpen(null)} />}
      {open === 'pair' && <PairTabletModal siteId={siteId} guard={guard} onClose={() => setOpen('list')} />}
    </>
  )
}
