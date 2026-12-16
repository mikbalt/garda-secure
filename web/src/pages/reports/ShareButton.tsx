import { useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Share2 } from 'lucide-react'
import apiClient, { fetchFile, saveFile } from '../../api/client'
import { useDownloadErrorToast } from '../../components/toast/context'
import { Button } from '../../components/ui/Button'
import { Modal } from '../../components/ui/Modal'
import { useT } from '../../i18n/context'
import type { Site } from '../../types'

interface Props {
  site: Site
  /** What the share audit records; the dates are site-local and inclusive. */
  report: 'daily' | 'monthly' | 'patrol' | 'compliance' | 'incidents' | 'kpi' | 'proofpack' | 'payroll'
  from: string
  to: string
  /** Report name and period as shown on the page; they prefill the WhatsApp message. */
  title: string
  period: string
  /** Path, parameters and fallback name, as for downloadFile. */
  file: Parameters<typeof fetchFile>
}

export type ShareInfo = Pick<Props, 'report' | 'from' | 'to'>

/**
 * Shares a report file through the WhatsApp app of the device (D-138): the
 * browser's share sheet where it takes files, otherwise a download plus wa.me,
 * which cannot attach a file.
 */
export function ShareButton({ disabled, ...props }: Props & { disabled?: boolean }) {
  const t = useT()
  const [open, setOpen] = useState(false)
  return (
    <>
      <Button variant="secondary" onClick={() => setOpen(true)} disabled={disabled}>
        <Share2 className="h-4 w-4" aria-hidden="true" />
        {t('share.action')}
      </Button>
      {open && <ShareDialog {...props} onClose={() => setOpen(false)} />}
    </>
  )
}

function ShareDialog({ site, report, from, to, title, period, file: request, onClose }: Props & { onClose: () => void }) {
  const t = useT()
  const onError = useDownloadErrorToast()
  // Fetched when the dialog opens, not on confirm: browsers allow a share sheet or
  // a new tab only within seconds of the click, and a report can take longer.
  const { data: file } = useQuery({
    queryKey: ['share-file', ...request],
    queryFn: () =>
      fetchFile(...request).catch(async (err) => {
        await onError(err)
        onClose()
        throw err
      }),
    retry: false,
    staleTime: Infinity,
    gcTime: 0,
  })
  // Chrome's canShare says yes to .xlsx, then share() refuses it.
  const native = !!file && !file.name.endsWith('.xlsx') && !!navigator.canShare?.({ files: [file] })

  const share = useMutation({
    mutationFn: async (f: File) => {
      // Recorded before it leaves: no row, no share.
      await apiClient.post('/reports/share-audit', { site_id: site.id, report, from, to })
      if (native) {
        await navigator.share({ files: [f] }).catch((err: Error) => {
          if (err.name !== 'AbortError') throw err // closing the share sheet is not an error
        })
      } else {
        saveFile(f)
        window.open(`https://wa.me/?text=${encodeURIComponent(t('share.text', { report: title, site: site.name, period }))}`, '_blank', 'noopener')
      }
    },
    onSuccess: onClose,
    onError,
  })

  return (
    <Modal
      open
      onClose={onClose}
      title={t('share.title')}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} data-autofocus>
            {t('common.cancel')}
          </Button>
          <Button loading={!file || share.isPending} onClick={() => file && share.mutate(file)}>
            {t('share.confirm')}
          </Button>
        </>
      }
    >
      <div className="space-y-3 text-sm text-gray-600">
        <p>{t('share.warn')}</p>
        {file && !native && <p>{t('share.manual', { file: file.name })}</p>}
      </div>
    </Modal>
  )
}
