import { useState, type FormEvent } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import apiClient from '../../../api/client'
import { useToast } from '../../../components/toast/context'
import { Button } from '../../../components/ui/Button'
import { Field, FormError, Input } from '../../../components/ui/Form'
import { Modal } from '../../../components/ui/Modal'
import { useI18n, type Key } from '../../../i18n/context'
import { errorText } from '../../../i18n/errors'
import { FIGURES } from '../../reports/payroll/columns'
import type { PayrollExportTemplate } from '../../../types'

/** What the editor opens with: a stored template (with its id), a clone or a blank one. */
export type TemplateDraft = Pick<PayrollExportTemplate, 'name' | 'format' | 'column_mapping'> & { id?: string }

/** The fields of a payroll line a column can show (`value` of backend/internal/payroll/export). */
const FIELDS: { key: string; label: Key }[] = [
  { key: 'employee_id', label: 'payroll.templates.employeeId' },
  { key: 'guard_name', label: 'common.guard' },
  ...FIGURES,
]
const FORMATS = ['csv', 'xlsx'] as const
const MAX = 100

export function TemplateEditor({ clientId, draft, onClose }: { clientId: string; draft: TemplateDraft; onClose: () => void }) {
  const { t, lang } = useI18n()
  const qc = useQueryClient()
  const toast = useToast()
  const [name, setName] = useState(draft.name)
  const [format, setFormat] = useState(draft.format)
  // The template's columns in their order, then the fields it leaves out.
  const [columns, setColumns] = useState(() => [
    ...(draft.column_mapping ?? []),
    ...FIELDS.filter((f) => !(draft.column_mapping ?? []).some((c) => c.our_field === f.key)).map((f) => ({ our_field: f.key, their_column: '' })),
  ])
  const used = columns.filter((c) => c.their_column.trim())

  const save = useMutation({
    mutationFn: async () => {
      if (draft.id) await apiClient.put(`/payroll/export-templates/${draft.id}`, { name, column_mapping: used })
      else await apiClient.post('/payroll/export-templates', { client_id: clientId, name, format, column_mapping: used })
    },
    onSuccess: () => {
      toast.success(t('payroll.templates.saved'))
      qc.invalidateQueries({ queryKey: ['payroll-export-templates'] })
      onClose()
    },
  })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate()
  }
  const fieldLabel = (key: string) => {
    const f = FIELDS.find((x) => x.key === key)
    return f ? t(f.label) : key
  }

  return (
    <Modal
      open
      onClose={onClose}
      size="lg"
      title={draft.id ? t('payroll.templates.editTitle', { name: draft.name }) : t('payroll.templates.add')}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form="payroll-template-form" loading={save.isPending}>
            {t('common.save')}
          </Button>
        </>
      }
    >
      <form id="payroll-template-form" onSubmit={submit} noValidate className="space-y-5">
        <FormError message={save.error ? errorText(save.error, lang) : null} />
        <Field label={t('common.name')} required>
          <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={MAX} autoComplete="off" />
        </Field>
        <fieldset disabled={!!draft.id}>
          <legend className="mb-1.5 block text-sm font-medium text-gray-700">{t('payroll.templates.format')}</legend>
          <div className="flex gap-5">
            {FORMATS.map((f) => (
              <label key={f} className="flex items-center gap-2 text-sm text-gray-900">
                <input
                  type="radio"
                  name="template-format"
                  className="h-4 w-4 border-gray-300 text-primary-600 focus:ring-2 focus:ring-primary-500"
                  checked={format === f}
                  onChange={() => setFormat(f)}
                />
                {f.toUpperCase()}
              </label>
            ))}
          </div>
        </fieldset>
        <fieldset>
          <legend className="block text-sm font-medium text-gray-700">{t('payroll.templates.columns')}</legend>
          <p className="mb-3 mt-1 text-xs text-gray-500">{t('payroll.templates.columnsHint')}</p>
          <div className="grid gap-4 sm:grid-cols-2">
            {columns.map((c) => (
              <Field key={c.our_field} label={fieldLabel(c.our_field)}>
                <Input
                  value={c.their_column}
                  onChange={(e) => setColumns((cs) => cs.map((x) => (x.our_field === c.our_field ? { ...x, their_column: e.target.value } : x)))}
                  maxLength={MAX}
                  autoComplete="off"
                />
              </Field>
            ))}
          </div>
        </fieldset>
        <section aria-labelledby="template-preview">
          <h3 id="template-preview" className="mb-1.5 text-sm font-medium text-gray-700">
            {t('payroll.templates.preview')}
          </h3>
          {used.length === 0 ? (
            <p className="text-sm text-gray-500">{t('payroll.templates.previewEmpty')}</p>
          ) : (
            <ol aria-labelledby="template-preview" className="flex flex-wrap gap-2">
              {used.map((c) => (
                <li key={c.our_field} className="max-w-full break-words rounded-md bg-gray-100 px-2 py-1 text-xs text-gray-800">
                  {c.their_column.trim()}
                </li>
              ))}
            </ol>
          )}
        </section>
      </form>
    </Modal>
  )
}
