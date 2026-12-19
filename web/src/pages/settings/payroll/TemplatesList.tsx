import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Copy, Pencil, Plus, Trash2 } from 'lucide-react'
import apiClient, { apiGet } from '../../../api/client'
import { useToast } from '../../../components/toast/context'
import { Badge } from '../../../components/ui/Badge'
import { Button } from '../../../components/ui/Button'
import { FormError } from '../../../components/ui/Form'
import { Notice } from '../../../components/ui/States'
import { Table, type Column } from '../../../components/ui/Table'
import { useI18n } from '../../../i18n/context'
import { errorText } from '../../../i18n/errors'
import { ConfirmDialog, SectionHeader } from '../kit'
import { TemplateEditor, type TemplateDraft } from './TemplateEditor'
import type { PayrollExportTemplate, Site } from '../../../types'

const BLANK: TemplateDraft = { name: '', format: 'csv', column_mapping: [] }

/** The file layouts of the payroll export: bundled ones to clone, the client's own to edit (D-137). */
export function TemplatesList({ site }: { site: Site }) {
  const { t, lang } = useI18n()
  const qc = useQueryClient()
  const toast = useToast()
  const [draft, setDraft] = useState<TemplateDraft | null>(null)
  const [removing, setRemoving] = useState<PayrollExportTemplate | null>(null)
  const clientId = site.client_org_id

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['payroll-export-templates', site.id],
    queryFn: () => apiGet<PayrollExportTemplate[]>('/payroll/export-templates', { site_id: site.id }),
  })
  const del = useMutation({
    mutationFn: (id: string) => apiClient.delete(`/payroll/export-templates/${id}`),
    onSuccess: () => {
      toast.success(t('payroll.templates.deleted'))
      qc.invalidateQueries({ queryKey: ['payroll-export-templates'] })
      setRemoving(null)
    },
  })

  const columns: Column<PayrollExportTemplate>[] = [
    {
      key: 'name',
      header: t('common.name'),
      className: 'min-w-[12rem]',
      cell: (x) => (
        <span className="flex flex-wrap items-center gap-2 font-medium text-gray-900">
          {x.name}
          {x.is_bundled && <Badge>{t('payroll.templates.bundled')}</Badge>}
        </span>
      ),
    },
    { key: 'format', header: t('payroll.templates.format'), cell: (x) => x.format.toUpperCase() },
    { key: 'columns', header: t('payroll.templates.columns'), className: 'min-w-[14rem]', cell: (x) => (x.column_mapping ?? []).map((c) => c.their_column).join(', ') },
  ]
  if (clientId) {
    columns.push({
      key: 'actions',
      header: <span className="sr-only">{t('common.actions')}</span>,
      stickyEnd: true,
      cell: (x) => (
        <div className="flex justify-end gap-1">
          {x.is_bundled ? (
            <Button
              size="sm"
              variant="secondary"
              onClick={() => setDraft({ name: t('payroll.templates.copyName', { name: x.name }), format: x.format, column_mapping: x.column_mapping })}
              aria-label={`${t('payroll.templates.clone')} — ${x.name}`}
            >
              <Copy className="h-4 w-4" aria-hidden="true" />
              {t('payroll.templates.clone')}
            </Button>
          ) : (
            <>
              <Button size="sm" variant="ghost" onClick={() => setDraft(x)} aria-label={`${t('common.edit')} — ${x.name}`}>
                <Pencil className="h-4 w-4" aria-hidden="true" />
              </Button>
              <Button size="sm" variant="ghost" onClick={() => setRemoving(x)} aria-label={`${t('common.delete')} — ${x.name}`}>
                <Trash2 className="h-4 w-4" aria-hidden="true" />
              </Button>
            </>
          )}
        </div>
      ),
    })
  }

  return (
    <>
      <SectionHeader
        title={t('payroll.templates.title')}
        description={t('payroll.templates.intro', { site: site.name })}
        actions={
          clientId && (
            <Button onClick={() => setDraft(BLANK)}>
              <Plus className="h-4 w-4" aria-hidden="true" />
              {t('payroll.templates.add')}
            </Button>
          )
        }
      />
      {clientId ? <Notice>{t('payroll.templates.errors.bundled_readonly')}</Notice> : <Notice tone="warn">{t('payroll.templates.noClient')}</Notice>}
      <Table columns={columns} rows={data} rowKey={(x) => x.id} isLoading={isLoading} error={error} onRetry={() => refetch()} caption={t('payroll.templates.title')} />
      {draft && clientId && <TemplateEditor clientId={clientId} draft={draft} onClose={() => setDraft(null)} />}
      {removing && (
        <ConfirmDialog
          title={t('payroll.templates.deleteTitle')}
          message={t('payroll.templates.deleteBody', { name: removing.name })}
          confirmLabel={t('common.delete')}
          loading={del.isPending}
          error={<FormError message={del.error ? errorText(del.error, lang) : null} />}
          onConfirm={() => del.mutate(removing.id)}
          onClose={() => {
            del.reset()
            setRemoving(null)
          }}
        />
      )}
    </>
  )
}
