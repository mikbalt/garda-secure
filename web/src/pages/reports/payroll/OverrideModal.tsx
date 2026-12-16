import { useState, type FormEvent } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import apiClient from '../../../api/client'
import { Button } from '../../../components/ui/Button'
import { Field, FormError, Input, Textarea } from '../../../components/ui/Form'
import { Modal } from '../../../components/ui/Modal'
import { useToast } from '../../../components/toast/context'
import { useI18n } from '../../../i18n/context'
import { errorText } from '../../../i18n/errors'
import { formatMonth } from '../format'
import { FIGURES } from './columns'
import type { PayrollMonthly, PayrollOverride } from '../../../types'

interface Props {
  report: PayrollMonthly
  guardName: (id: string) => string
  onClose: () => void
}

/** Admin correction of a closed month (D-135): every line is sent, changed or not. */
export function OverrideModal({ report, guardName, onClose }: Props) {
  const { t, lang } = useI18n()
  const toast = useToast()
  const qc = useQueryClient()
  // Text while typing, so a cleared field is empty and not 0.
  const [figures, setFigures] = useState(() => report.lines.map((l) => FIGURES.map((f) => String(l[f.key]))))
  const [reason, setReason] = useState('')

  const save = useMutation({
    mutationFn: () =>
      apiClient.post<PayrollOverride>('/reports/payroll/override', {
        recap_run_id: report.recap_run_id,
        reason: reason.trim(),
        after_lines: report.lines.map((l, i) => ({ ...l, ...Object.fromEntries(FIGURES.map((f, j) => [f.key, Number(figures[i][j])])) })),
      }),
    onSuccess: () => {
      toast.success(t('payroll.override.saved'))
      onClose()
    },
    // Also after a refusal: the report behind the dialog may be out of date.
    onSettled: () => qc.invalidateQueries({ queryKey: ['report-payroll', report.site_id] }),
  })

  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate()
  }
  const change = (row: number, col: number, value: string) =>
    setFigures((all) => all.map((r, i) => (i === row ? r.map((v, j) => (j === col ? value : v)) : r)))

  return (
    <Modal
      open
      onClose={onClose}
      size="xl"
      title={t('payroll.override.title', { month: formatMonth(report.period, lang) })}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form="payroll-override-form" loading={save.isPending}>
            {t('payroll.override.save')}
          </Button>
        </>
      }
    >
      <form id="payroll-override-form" onSubmit={submit} className="space-y-5">
        <p className="text-sm text-gray-600">{t('payroll.override.intro')}</p>
        <FormError message={save.error ? errorText(save.error, lang) : null} />
        <div className="scroll-thin overflow-x-auto rounded-xl border border-gray-200/80">
          <table className="min-w-full text-sm">
            <thead className="border-b border-gray-200 bg-gray-50/80 text-xs text-gray-600">
              <tr>
                <th scope="col" className="sticky left-0 z-[1] bg-gray-50 px-3 py-2 text-left font-semibold">
                  {t('common.guard')}
                </th>
                {FIGURES.map((f) => (
                  <th key={f.key} scope="col" className="px-2 py-2 text-right font-semibold">
                    {t(f.label)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-gray-100">
              {report.lines.map((l, i) => (
                <tr key={l.guard_id}>
                  <th scope="row" className="sticky left-0 z-[1] bg-surface px-3 py-2 text-left font-medium text-gray-900">
                    {guardName(l.guard_id)}
                  </th>
                  {FIGURES.map((f, j) => (
                    <td key={f.key} className="px-2 py-2">
                      <Input
                        type="number"
                        required
                        min={0}
                        max={f.digits ? 744 : 1_000_000_000_000}
                        step={f.digits ? 0.1 : 1}
                        aria-label={`${guardName(l.guard_id)} — ${t(f.label)}`}
                        className={`text-right tabular-nums ${f.digits ? 'min-w-[5rem]' : 'min-w-[8rem]'}`}
                        value={figures[i][j]}
                        onChange={(e) => change(i, j, e.target.value)}
                      />
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <Field label={t('common.reason')} required hint={t('payroll.override.reasonHint')}>
          <Textarea value={reason} onChange={(e) => setReason(e.target.value)} maxLength={1000} />
        </Field>
      </form>
    </Modal>
  )
}
