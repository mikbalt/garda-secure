import { useMemo, useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, Trash2 } from 'lucide-react'
import { useSearchParams } from 'react-router-dom'
import apiClient, { apiGet } from '../../api/client'
import { RequireSite } from '../../components/RequireSite'
import { TableSkeleton } from '../../components/LoadingSkeleton'
import { Button } from '../../components/ui/Button'
import { Field, FormError, Input, Select } from '../../components/ui/Form'
import { Modal } from '../../components/ui/Modal'
import { EmptyState, ErrorState, Notice } from '../../components/ui/States'
import { TabPanel, Tabs, type TabItem } from '../../components/ui/Tabs'
import { useErrorToast, useToast } from '../../components/toast/context'
import { useAuth } from '../../hooks/useAuth'
import { useI18n } from '../../i18n/context'
import { errorText } from '../../i18n/errors'
import { ConfirmDialog, SectionHeader } from './kit'
import { TemplatesList } from './payroll/TemplatesList'
import type { PayrollRule, PayrollRuleKind, Site } from '../../types'

const KINDS: PayrollRuleKind[] = ['overtime_daily', 'overtime_weekly', 'night_diff', 'holiday_multiplier', 'shift_allowance']
type Scope = 'client' | 'site' | 'guard_group'
const SCOPES: Scope[] = ['client', 'site', 'guard_group']

interface DraftParams {
  threshold_hours: string
  multiplier: string
  window_start: string
  window_end: string
  scope: 'public' | 'client'
  amount_rupiah: string
  applies_to: 'every_shift' | 'night' | 'holiday'
}

const emptyDraft: DraftParams = {
  threshold_hours: '8',
  multiplier: '1.5',
  window_start: '22:00',
  window_end: '05:00',
  scope: 'public',
  amount_rupiah: '25000',
  applies_to: 'every_shift',
}

function paramsPayload(kind: PayrollRuleKind, d: DraftParams): Record<string, number | string> {
  switch (kind) {
    case 'overtime_daily':
    case 'overtime_weekly':
      return { threshold_hours: Number(d.threshold_hours), multiplier: Number(d.multiplier) }
    case 'night_diff':
      return { window_start: d.window_start, window_end: d.window_end, multiplier: Number(d.multiplier) }
    case 'holiday_multiplier':
      return { multiplier: Number(d.multiplier), scope: d.scope }
    case 'shift_allowance':
      return { amount_rupiah: Number(d.amount_rupiah), applies_to: d.applies_to }
  }
}

function describeParams(rule: PayrollRule): string {
  const p = rule.params
  switch (rule.rule_kind) {
    case 'overtime_daily':
    case 'overtime_weekly':
      return `${p.threshold_hours} h, ${p.multiplier}x`
    case 'night_diff':
      return `${p.window_start}–${p.window_end}, ${p.multiplier}x`
    case 'holiday_multiplier':
      return `${p.multiplier}x (${p.scope})`
    case 'shift_allowance':
      return `Rp ${p.amount_rupiah} · ${p.applies_to}`
  }
}

function scopeOf(rule: PayrollRule): Scope {
  if (rule.guard_group_id) return 'guard_group'
  if (rule.site_id) return 'site'
  return 'client'
}

function AddRuleModal({ site, onClose }: { site: Site; onClose: () => void }) {
  const { t, lang } = useI18n()
  const qc = useQueryClient()
  const toast = useToast()
  const [scope, setScope] = useState<Scope>('client')
  const [kind, setKind] = useState<PayrollRuleKind>('overtime_daily')
  const [groupID, setGroupID] = useState('')
  const [draft, setDraft] = useState<DraftParams>(emptyDraft)
  const today = new Date().toISOString().slice(0, 10)
  const [validFrom, setValidFrom] = useState(today)
  const [validTo, setValidTo] = useState('')

  const add = useMutation({
    mutationFn: () =>
      apiClient.post('/payroll/rules', {
        site_id: site.id,
        scope,
        guard_group_id: scope === 'guard_group' ? groupID : undefined,
        rule_kind: kind,
        params: paramsPayload(kind, draft),
        valid_from: validFrom,
        valid_to: validTo || undefined,
      }),
    onSuccess: () => {
      toast.success(t('adm.pay.added'))
      qc.invalidateQueries({ queryKey: ['payroll-rules', site.id] })
      onClose()
    },
  })

  const submit = (e: FormEvent) => {
    e.preventDefault()
    add.mutate()
  }

  const setField = (k: keyof DraftParams, v: string) => setDraft((d) => ({ ...d, [k]: v }))

  return (
    <Modal
      open
      onClose={onClose}
      title={t('adm.pay.add')}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form="add-payroll-form" loading={add.isPending}>
            <Plus className="h-4 w-4" aria-hidden="true" />
            {t('adm.pay.add')}
          </Button>
        </>
      }
    >
      <form id="add-payroll-form" onSubmit={submit} noValidate className="space-y-4">
        <FormError message={add.error ? errorText(add.error, lang) : null} />
        <Notice tone="info">{t('adm.pay.applyNote')}</Notice>
        <Field label={t('adm.pay.field.scope')} required>
          <Select value={scope} onChange={(e) => setScope(e.target.value as Scope)}>
            {SCOPES.map((s) => (
              <option key={s} value={s}>
                {t(`adm.pay.scope.${s}` as const)}
              </option>
            ))}
          </Select>
        </Field>
        {scope === 'guard_group' && (
          <Field label={t('adm.pay.field.guardGroup')} required hint={t('adm.pay.field.guardGroupHint')}>
            <Input value={groupID} onChange={(e) => setGroupID(e.target.value)} autoComplete="off" />
          </Field>
        )}
        <Field label={t('adm.pay.field.kind')} required>
          <Select value={kind} onChange={(e) => setKind(e.target.value as PayrollRuleKind)}>
            {KINDS.map((k) => (
              <option key={k} value={k}>
                {t(`adm.pay.kind.${k}` as const)}
              </option>
            ))}
          </Select>
        </Field>

        {(kind === 'overtime_daily' || kind === 'overtime_weekly') && (
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label={t('adm.pay.field.threshold_hours')} required>
              <Input type="number" step="0.5" min="0" max="168" value={draft.threshold_hours} onChange={(e) => setField('threshold_hours', e.target.value)} />
            </Field>
            <Field label={t('adm.pay.field.multiplier')} required>
              <Input type="number" step="0.05" min="0" max="10" value={draft.multiplier} onChange={(e) => setField('multiplier', e.target.value)} />
            </Field>
          </div>
        )}
        {kind === 'night_diff' && (
          <div className="grid gap-4 sm:grid-cols-3">
            <Field label={t('adm.pay.field.window_start')} required>
              <Input value={draft.window_start} onChange={(e) => setField('window_start', e.target.value)} />
            </Field>
            <Field label={t('adm.pay.field.window_end')} required>
              <Input value={draft.window_end} onChange={(e) => setField('window_end', e.target.value)} />
            </Field>
            <Field label={t('adm.pay.field.multiplier')} required>
              <Input type="number" step="0.05" min="0" max="10" value={draft.multiplier} onChange={(e) => setField('multiplier', e.target.value)} />
            </Field>
          </div>
        )}
        {kind === 'holiday_multiplier' && (
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label={t('adm.pay.field.multiplier')} required>
              <Input type="number" step="0.05" min="0" max="10" value={draft.multiplier} onChange={(e) => setField('multiplier', e.target.value)} />
            </Field>
            <Field label={t('adm.pay.field.holidayScope')} required>
              <Select value={draft.scope} onChange={(e) => setField('scope', e.target.value)}>
                <option value="public">{t('adm.pay.field.holidayScope.public')}</option>
                <option value="client">{t('adm.pay.field.holidayScope.client')}</option>
              </Select>
            </Field>
          </div>
        )}
        {kind === 'shift_allowance' && (
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label={t('adm.pay.field.amount_rupiah')} required>
              <Input type="number" step="1" min="0" value={draft.amount_rupiah} onChange={(e) => setField('amount_rupiah', e.target.value)} />
            </Field>
            <Field label={t('adm.pay.field.applies_to')} required>
              <Select value={draft.applies_to} onChange={(e) => setField('applies_to', e.target.value)}>
                <option value="every_shift">{t('adm.pay.field.applies_to.every_shift')}</option>
                <option value="night">{t('adm.pay.field.applies_to.night')}</option>
                <option value="holiday">{t('adm.pay.field.applies_to.holiday')}</option>
              </Select>
            </Field>
          </div>
        )}

        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={t('adm.pay.field.validFrom')} required>
            <Input type="date" value={validFrom} onChange={(e) => setValidFrom(e.target.value)} />
          </Field>
          <Field label={t('adm.pay.field.validTo')} optional>
            <Input type="date" value={validTo} onChange={(e) => setValidTo(e.target.value)} />
          </Field>
        </div>
      </form>
    </Modal>
  )
}

function PayrollForSite({ site }: { site: Site }) {
  const { t } = useI18n()
  const qc = useQueryClient()
  const toast = useToast()
  const onError = useErrorToast()
  const [modal, setModal] = useState(false)
  const [removing, setRemoving] = useState<PayrollRule | null>(null)

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['payroll-rules', site.id],
    queryFn: () => apiGet<PayrollRule[]>('/payroll/rules', { site_id: site.id }),
    enabled: !!site.client_org_id,
  })
  const del = useMutation({
    mutationFn: (id: string) => apiClient.delete(`/payroll/rules/${id}`),
    onSuccess: () => {
      toast.success(t('adm.pay.removed'))
      qc.invalidateQueries({ queryKey: ['payroll-rules', site.id] })
      setRemoving(null)
    },
    onError,
  })

  const rules = useMemo(() => [...(data ?? [])].sort((a, b) => a.created_at.localeCompare(b.created_at)), [data])

  if (!site.client_org_id) {
    return (
      <>
        <SectionHeader title={t('adm.set.payroll')} description={t('adm.set.payrollDesc')} />
        <Notice tone="warn">{t('adm.pay.introNoClient')}</Notice>
      </>
    )
  }

  return (
    <>
      <SectionHeader
        title={t('adm.set.payroll')}
        description={t('adm.pay.intro', { site: site.name })}
        actions={
          <Button onClick={() => setModal(true)}>
            <Plus className="h-4 w-4" aria-hidden="true" />
            {t('adm.pay.add')}
          </Button>
        }
      />
      {isLoading ? (
        <TableSkeleton />
      ) : error ? (
        <ErrorState error={error} onRetry={() => refetch()} />
      ) : rules.length === 0 ? (
        <EmptyState icon={Plus} title={t('adm.pay.empty')} message={t('adm.pay.applyNote')} />
      ) : (
        <div className="overflow-x-auto rounded-2xl border border-gray-200 bg-surface shadow-card">
          <table className="min-w-full divide-y divide-gray-200 text-sm">
            <thead className="bg-gray-50">
              <tr>
                <th className="px-4 py-2 text-left font-medium text-gray-700">{t('adm.pay.table.kind')}</th>
                <th className="px-4 py-2 text-left font-medium text-gray-700">{t('adm.pay.table.scope')}</th>
                <th className="px-4 py-2 text-left font-medium text-gray-700">{t('adm.pay.table.params')}</th>
                <th className="px-4 py-2 text-left font-medium text-gray-700">{t('adm.pay.table.valid')}</th>
                <th aria-hidden="true" className="px-2 py-2" />
              </tr>
            </thead>
            <tbody className="divide-y divide-gray-200">
              {rules.map((r) => (
                <tr key={r.id}>
                  <td className="px-4 py-2 font-medium text-gray-900">{t(`adm.pay.kind.${r.rule_kind}` as const)}</td>
                  <td className="px-4 py-2 text-gray-700">{t(`adm.pay.scope.${scopeOf(r)}` as const)}</td>
                  <td className="px-4 py-2 text-gray-700 tabular-nums">{describeParams(r)}</td>
                  <td className="px-4 py-2 text-gray-700 tabular-nums">
                    {r.valid_from}
                    {r.valid_to ? ` → ${r.valid_to}` : ''}
                  </td>
                  <td className="px-2 py-2 text-right">
                    <Button variant="ghost" size="sm" onClick={() => setRemoving(r)} aria-label={t('adm.pay.remove')}>
                      <Trash2 className="h-4 w-4" aria-hidden="true" />
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {modal && <AddRuleModal site={site} onClose={() => setModal(false)} />}
      <ConfirmDialog
        open={!!removing}
        title={t('adm.pay.removeTitle')}
        message={removing ? t('adm.pay.removeBody', { kind: t(`adm.pay.kind.${removing.rule_kind}` as const) }) : ''}
        confirmLabel={t('adm.pay.remove')}
        loading={del.isPending}
        onConfirm={() => removing && del.mutate(removing.id)}
        onClose={() => setRemoving(null)}
      />
    </>
  )
}

type View = 'rules' | 'templates'

/** Payroll rules and, under `?view=templates`, the export templates (D-137). */
export function PayrollTab() {
  const { t } = useI18n()
  const { can } = useAuth()
  const [params, setParams] = useSearchParams()
  const tabs: TabItem<View>[] = [{ key: 'rules', label: t('adm.set.payroll') }]
  if (can('editPayrollTemplates')) tabs.push({ key: 'templates', label: t('payroll.templates.title') })
  const view: View = tabs.some((x) => x.key === params.get('view')) ? (params.get('view') as View) : 'rules'
  return (
    <RequireSite>
      {(site) => (
        <>
          <Tabs
            idBase="pay"
            label={t('adm.set.payroll')}
            tabs={tabs}
            active={view}
            onChange={(v) =>
              setParams(
                (prev) => {
                  const next = new URLSearchParams(prev)
                  next.set('view', v)
                  return next
                },
                { replace: true }
              )
            }
          />
          <TabPanel idBase="pay" active={view} className="mt-5">
            {view === 'rules' ? <PayrollForSite key={site.id} site={site} /> : <TemplatesList key={site.id} site={site} />}
          </TabPanel>
        </>
      )}
    </RequireSite>
  )
}
