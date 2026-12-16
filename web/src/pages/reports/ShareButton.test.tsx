import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { I18nProvider } from '../../i18n/I18nProvider'
import { ReportShell } from './ReportShell'
import { ShareButton } from './ShareButton'
import type { Site } from '../../types'

const fetchFile = vi.fn()
const saveFile = vi.fn()
const post = vi.fn()
vi.mock('../../api/client', () => ({
  fetchFile: (...a: unknown[]) => fetchFile(...a),
  saveFile: (...a: unknown[]) => saveFile(...a),
  default: { post: (...a: unknown[]) => post(...a) },
}))
vi.mock('../../config', () => ({ config: { apiUrl: '/api/v1', demo: false, realms: [] } }))
const onError = vi.fn()
vi.mock('../../components/toast/context', () => ({ useDownloadErrorToast: () => onError }))

const site = { id: 's1', name: 'Gate A & B', timezone: 'Asia/Jakarta', active: true, created_at: '' } as Site
const csv = new File(['a'], 'recap.csv', { type: 'text/csv' })
let openTab: ReturnType<typeof vi.spyOn>
const nativeShare = vi.fn()

/** The Web Share API, which jsdom does not have. */
function withWebShare() {
  Object.assign(navigator, { canShare: () => true, share: nativeShare })
}

async function confirmShare(ui = <ShareButton site={site} report="monthly" from="2026-10-01" to="2026-10-31" title="Monthly recap" period="October 2026" file={['/x', { month: '2026-10' }, 'recap.csv']} />) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <I18nProvider>{ui}</I18nProvider>
    </QueryClientProvider>,
  )
  fireEvent.click(screen.getByRole('button', { name: /^(Share to|Bagikan ke) WhatsApp$/ }))
  const confirm = screen.getByRole('button', { name: /^(Share|Bagikan)$/ })
  await waitFor(() => expect(confirm).toBeEnabled())
  fireEvent.click(confirm)
}
const closed = () => waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())

beforeEach(() => {
  fetchFile.mockReset().mockResolvedValue(csv)
  saveFile.mockReset()
  post.mockReset().mockResolvedValue({})
  onError.mockReset()
  nativeShare.mockReset().mockResolvedValue(undefined)
  openTab = vi.spyOn(window, 'open').mockReturnValue(null)
})
afterEach(() => {
  Reflect.deleteProperty(navigator, 'canShare')
  Reflect.deleteProperty(navigator, 'share')
})

describe('ShareButton', () => {
  it('hands the file to the share sheet, after the audit row', async () => {
    withWebShare()
    nativeShare.mockImplementation(() => {
      expect(post).toHaveBeenCalledWith('/reports/share-audit', { site_id: 's1', report: 'monthly', from: '2026-10-01', to: '2026-10-31' })
      return Promise.resolve()
    })
    await confirmShare()
    await closed()
    expect(nativeShare).toHaveBeenCalledWith({ files: [csv] })
    expect(openTab).not.toHaveBeenCalled()
    expect(saveFile).not.toHaveBeenCalled()
  })

  it('downloads the file and opens wa.me with a prefilled text where files cannot be shared', async () => {
    await confirmShare()
    await closed()
    expect(post).toHaveBeenCalledTimes(1)
    expect(saveFile).toHaveBeenCalledWith(csv)
    expect(openTab).toHaveBeenCalledWith('https://wa.me/?text=Monthly%20recap%2C%20Gate%20A%20%26%20B%2C%20October%202026', '_blank', 'noopener')
  })

  it('downloads an .xlsx even when the browser claims it can share it (Chrome refuses it later)', async () => {
    withWebShare()
    fetchFile.mockResolvedValue(new File(['a'], 'payroll.xlsx'))
    await confirmShare()
    await closed()
    expect(nativeShare).not.toHaveBeenCalled()
    expect(saveFile).toHaveBeenCalledTimes(1)
  })

  it('shares nothing when the audit row cannot be written', async () => {
    post.mockRejectedValue(new Error('down'))
    await confirmShare()
    await waitFor(() => expect(onError).toHaveBeenCalled())
    expect(saveFile).not.toHaveBeenCalled()
    expect(openTab).not.toHaveBeenCalled()
  })

  it('treats a closed share sheet as done, and any other refusal as an error', async () => {
    withWebShare()
    nativeShare.mockRejectedValueOnce(new DOMException('x', 'AbortError')).mockRejectedValueOnce(new DOMException('x', 'NotAllowedError'))
    await confirmShare()
    await closed()
    expect(onError).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: /WhatsApp$/ }))
    await waitFor(() => expect(screen.getByRole('button', { name: /^(Share|Bagikan)$/ })).toBeEnabled())
    fireEvent.click(screen.getByRole('button', { name: /^(Share|Bagikan)$/ }))
    await waitFor(() => expect(onError).toHaveBeenCalled())
  })

  it('closes with an error when the report cannot be made', async () => {
    fetchFile.mockRejectedValue(new Error('boom'))
    render(
      <QueryClientProvider client={new QueryClient()}>
        <I18nProvider>
          <ShareButton site={site} report="daily" from="2026-10-01" to="2026-10-01" title="Daily" period="1 October" file={['/x', {}, 'x.csv']} />
        </I18nProvider>
      </QueryClientProvider>,
    )
    fireEvent.click(screen.getByRole('button'))
    await closed()
    expect(onError).toHaveBeenCalledTimes(1)
    expect(post).not.toHaveBeenCalled()
  })

  it.each([
    [undefined, 'csv'],
    [['xlsx', 'csv', 'pdf'] as const, 'pdf'],
  ])('a report offering %s is shared as %s, with the filters of the page', async (formats, format) => {
    await confirmShare(
      <ReportShell site={site} title="T" period="P" filters={null} share={{ report: 'incidents', from: '2026-10-01', to: '2026-10-02' }}
        csv={{ path: '/reports/incidents', params: { site_id: 's1', type: 'theft' }, filename: 'incidents', formats: formats && [...formats] }}>
        {null}
      </ReportShell>,
    )
    await closed()
    expect(fetchFile).toHaveBeenCalledWith('/reports/incidents', { site_id: 's1', type: 'theft', format }, `incidents.${format}`)
  })
})
