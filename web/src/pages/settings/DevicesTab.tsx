import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Ban, BellOff, BellRing, Clock, MapPin, Pencil, RotateCcw, Tablet } from 'lucide-react'
import { devices } from '../../api/resources/devices'
import { TableSkeleton } from '../../components/LoadingSkeleton'
import { Badge, Dot } from '../../components/ui/Badge'
import { Button } from '../../components/ui/Button'
import { Field, FormError, Input, Select } from '../../components/ui/Form'
import { Modal } from '../../components/ui/Modal'
import { Card, EmptyState, ErrorState } from '../../components/ui/States'
import { useErrorToast, useToast } from '../../components/toast/context'
import { useSite } from '../../context/site'
import { useI18n } from '../../i18n/context'
import { errorText } from '../../i18n/errors'
import { formatDateTime } from '../../lib/time'
import { isOnline, relativeTime } from './format'
import { ConfirmDialog, IconTile, SectionHeader } from './kit'
import { PairTabletButton } from './PairTablet'
import { DeviceHealthDrawer, HealthBadge } from './DeviceHealthDrawer'
import type { Device } from '../../types'

const byName = (a: Device, b: Device) => a.name.localeCompare(b.name)

/** Whether a site is in another organisation than the tablet (D-104 I3). */
function otherRealm(device: Device, site: { keycloak_realm?: string }): boolean {
  return !!device.keycloak_realm && !!site.keycloak_realm && site.keycloak_realm !== device.keycloak_realm
}

/** Rename / move an active tablet, or re-activate a revoked one. */
function DeviceModal({ device, onClose }: { device: Device; onClose: () => void }) {
  const { t, lang } = useI18n()
  const { sites, siteId: currentSite } = useSite()
  const qc = useQueryClient()
  const toast = useToast()
  const reactivate = device.status !== 'active'
  const [name, setName] = useState(device.name)
  const [siteId, setSiteId] = useState(device.site_id ?? currentSite)
  const save = useMutation({
    mutationFn: () => devices.update(device.id, { name: name.trim() || device.name, site_id: siteId, status: 'active' }),
    onSuccess: () => {
      toast.success(reactivate ? t('dev.approved') : t('common.saved'))
      qc.invalidateQueries({ queryKey: devices.key })
      onClose()
    },
  })
  return (
    <Modal
      open
      onClose={onClose}
      title={reactivate ? t('adm.dev.reactivateTitle', { name: device.name }) : t('adm.dev.editTitle', { name: device.name })}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button onClick={() => save.mutate()} loading={save.isPending} disabled={!siteId}>
            {reactivate ? t('adm.dev.reactivate') : t('common.save')}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <FormError message={save.error ? errorText(save.error, lang) : null} />
        <Field label={t('adm.dev.name')} hint={t('adm.dev.nameHint')}>
          <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={100} />
        </Field>
        <Field label={t('common.site')} required hint={t('adm.dev.siteHint')}>
          <Select value={siteId} onChange={(e) => setSiteId(e.target.value)}>
            <option value="">—</option>
            {sites.map((s) => {
              const otherOrg = otherRealm(device, s)
              return (
                <option key={s.id} value={s.id} disabled={otherOrg}>
                  {s.name}
                  {otherOrg ? ` — ${t('adm.dev.otherRealm')}` : ''}
                </option>
              )
            })}
          </Select>
        </Field>
      </div>
    </Modal>
  )
}

function HowTo() {
  const { t } = useI18n()
  const steps = [
    { title: t('adm.dev.how1'), body: t('adm.dev.how1Body') },
    { title: t('adm.dev.how2'), body: t('adm.dev.how2Body') },
    { title: t('adm.dev.how3'), body: t('adm.dev.how3Body') },
  ]
  return (
    <Card title={t('adm.dev.howTitle')} description={t('adm.dev.howDesc')}>
      <ol className="grid gap-4 sm:grid-cols-3">
        {steps.map((s, i) => (
          <li key={s.title} className="flex gap-3">
            <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-primary-600 text-xs font-semibold text-action-fg">{i + 1}</span>
            <div className="min-w-0">
              <p className="text-sm font-semibold text-gray-900">{s.title}</p>
              <p className="mt-0.5 text-sm leading-relaxed text-gray-600">{s.body}</p>
            </div>
          </li>
        ))}
      </ol>
    </Card>
  )
}

export function DevicesTab() {
  const { t, lang } = useI18n()
  const { sites, site, siteId } = useSite()
  const tz = site?.timezone ?? 'Asia/Jakarta'
  const qc = useQueryClient()
  const toast = useToast()
  const onError = useErrorToast()
  const [editing, setEditing] = useState<Device | null>(null)
  const [revoking, setRevoking] = useState<Device | null>(null)
  const [healthOf, setHealthOf] = useState<Device | null>(null)

  const { data, isLoading, error, refetch } = useQuery({ ...devices.list(), refetchInterval: 30_000 })

  const revoke = useMutation({
    mutationFn: (d: Device) => devices.update(d.id, { name: d.name, site_id: d.site_id ?? null, status: 'revoked' }),
    onSuccess: () => {
      toast.success(t('dev.revoked'))
      qc.invalidateQueries({ queryKey: devices.key })
      setRevoking(null)
    },
    onError,
  })

  const siteName = (id?: string) => (id ? sites.find((s) => s.id === id)?.name ?? '—' : '—')
  const all = data ?? []
  const active = all.filter((d) => d.status === 'active').sort((a, b) => siteName(a.site_id).localeCompare(siteName(b.site_id)) || byName(a, b))
  const revoked = all.filter((d) => d.status === 'revoked').sort(byName)
  const now = Date.now()

  return (
    <>
      <SectionHeader title={t('adm.set.devices')} description={t('adm.dev.intro')} actions={<PairTabletButton siteId={siteId} />} />

      {isLoading ? (
        <TableSkeleton />
      ) : error ? (
        <ErrorState error={error} onRetry={() => refetch()} />
      ) : all.length === 0 ? (
        <div className="space-y-6">
          <EmptyState icon={Tablet} title={t('adm.dev.emptyTitle')} message={t('adm.dev.empty')} />
          <HowTo />
        </div>
      ) : (
        <div className="space-y-6">
          <Card title={t('adm.dev.activeTitle', { n: active.length })} description={t('adm.dev.activeDesc')} flush>
            {active.length === 0 ? (
              <p className="px-5 py-6 text-sm text-gray-500">{t('adm.dev.noActive')}</p>
            ) : (
              <ul className="divide-y divide-gray-100">
                {active.map((d) => {
                  const online = isOnline(d.last_seen_at, now)
                  return (
                    <li key={d.id} id={`device-${d.id}`} className="flex scroll-mt-24 flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3 sm:px-5">
                      <div className="flex min-w-0 flex-1 items-center gap-3">
                        <IconTile icon={Tablet} tone={online ? 'green' : 'gray'} size="sm" />
                        <div className="min-w-0">
                          <p className="truncate text-sm font-medium text-gray-900">{d.name}</p>
                          <p className="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-gray-500">
                            <span className="inline-flex items-center gap-1">
                              <MapPin className="h-3 w-3" aria-hidden="true" />
                              {siteName(d.site_id)}
                            </span>
                            <span className="inline-flex items-center gap-1" title={formatDateTime(d.last_seen_at, tz, lang)}>
                              <Clock className="h-3 w-3" aria-hidden="true" />
                              {d.last_seen_at ? t('adm.dev.lastSeen', { when: relativeTime(d.last_seen_at, lang, now) }) : t('adm.dev.neverSeen')}
                            </span>
                            {d.push_enabled !== undefined && (
                              <span className="inline-flex items-center gap-1" title={t(d.push_enabled ? 'push.dev.onHint' : 'push.dev.offHint')}>
                                {d.push_enabled ? <BellRing className="h-3 w-3" aria-hidden="true" /> : <BellOff className="h-3 w-3" aria-hidden="true" />}
                                {t(d.push_enabled ? 'push.dev.on' : 'push.dev.off')}
                              </span>
                            )}
                          </p>
                        </div>
                      </div>
                      <div className="flex flex-wrap items-center gap-2">
                        <HealthBadge device={d} onOpen={() => setHealthOf(d)} now={now} />
                        {online ? (
                          <Badge tone="green">
                            <Dot tone="green" pulse />
                            {t('adm.dev.online')}
                          </Badge>
                        ) : (
                          <Badge tone="gray" dot>
                            {t('adm.dev.offline')}
                          </Badge>
                        )}
                        <Button size="sm" variant="secondary" onClick={() => setEditing(d)} aria-label={`${t('common.edit')} — ${d.name}`}>
                          <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                          <span className="hidden sm:inline">{t('common.edit')}</span>
                        </Button>
                        <Button size="sm" variant="ghost" className="text-red-700 hover:bg-red-50 hover:text-red-800" onClick={() => setRevoking(d)} aria-label={`${t('dev.revoke')} — ${d.name}`}>
                          <Ban className="h-3.5 w-3.5" aria-hidden="true" />
                          <span className="hidden sm:inline">{t('dev.revoke')}</span>
                        </Button>
                      </div>
                    </li>
                  )
                })}
              </ul>
            )}
          </Card>

          {revoked.length > 0 && (
            <Card title={t('adm.dev.revokedTitle', { n: revoked.length })} description={t('adm.dev.revokedDesc')} flush>
              <ul className="divide-y divide-gray-100">
                {revoked.map((d) => (
                  <li key={d.id} id={`device-${d.id}`} className="flex scroll-mt-24 flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3 sm:px-5">
                    <div className="flex min-w-0 flex-1 items-center gap-3 opacity-70">
                      <IconTile icon={Tablet} tone="gray" size="sm" />
                      <div className="min-w-0">
                        <p className="truncate text-sm font-medium text-gray-700 line-through decoration-gray-300">{d.name}</p>
                        <p className="text-xs text-gray-500">{d.last_seen_at ? t('adm.dev.lastSeen', { when: relativeTime(d.last_seen_at, lang, now) }) : t('adm.dev.neverSeen')}</p>
                      </div>
                    </div>
                    <Button size="sm" variant="ghost" onClick={() => setEditing(d)} aria-label={`${t('adm.dev.reactivate')} — ${d.name}`}>
                      <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
                      {t('adm.dev.reactivate')}
                    </Button>
                  </li>
                ))}
              </ul>
            </Card>
          )}

          <HowTo />
        </div>
      )}

      {healthOf && (
        <DeviceHealthDrawer
          device={healthOf}
          siteName={siteName(healthOf.site_id)}
          tz={tz}
          onClose={() => setHealthOf(null)}
        />
      )}
      {editing && <DeviceModal device={editing} onClose={() => setEditing(null)} />}
      <ConfirmDialog
        open={!!revoking}
        title={t('adm.dev.revokeTitle', { name: revoking?.name ?? '' })}
        message={t('adm.dev.revokeBody')}
        confirmLabel={t('dev.revoke')}
        loading={revoke.isPending}
        onConfirm={() => revoking && revoke.mutate(revoking)}
        onClose={() => setRevoking(null)}
      />
    </>
  )
}
