import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { AxiosError, AxiosHeaders, type AxiosResponse } from 'axios'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { I18nProvider } from '../../../i18n/I18nProvider'
import { ToastProvider } from '../../../components/toast/ToastProvider'
import MonthlyPayrollReport from './MonthlyPayrollReport'

const apiGet = vi.fn()
const post = vi.fn()
const downloadFile = vi.fn()
let roles = ['admin']
vi.mock('../../../api/client', async (original) => ({
  ...(await original<typeof import('../../../api/client')>()),
  apiGet: (...a: unknown[]) => apiGet(...a),
  downloadFile: (...a: unknown[]) => downloadFile(...a),
  default: { post: (...a: unknown[]) => post(...a) },
}))
vi.mock('../../../config', () => ({ config: { apiUrl: '/api/v1', demo: false, realms: [] } }))
vi.mock('../../../hooks/useAuth', async () => {
  const { can } = await import('../../../lib/roles')
  return { useAuth: () => ({ can: (c: Parameters<typeof can>[1]) => can(roles, c) }) }
})
vi.mock('../../../context/site', () => ({ useSite: () => ({ site: { id: 's1', name: 'Gate A', timezone: 'Asia/Jakarta' } }) }))

const line = (guard_id: string) => ({ guard_id, site_id: 's1', base_hours: 8, overtime_hours: 0.5, night_hours: 0, holiday_hours: 0, allowance_rupiah: 25000, gross_rupiah: 25000 })
let runId: string

function setup() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter>
            <MonthlyPayrollReport />
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>
    </QueryClientProvider>,
  )
}
const reportCalls = () => apiGet.mock.calls.filter(([p]) => p === '/reports/payroll/monthly').length

beforeEach(() => {
  roles = ['admin']
  runId = 'run-1'
  post.mockReset()
  downloadFile.mockReset()
  apiGet.mockReset()
  apiGet.mockImplementation((path: string, params: { period: string }) =>
    Promise.resolve(
      path === '/guards'
        ? [{ id: 'g1', name: 'Budi' }]
        : path === '/payroll/export-templates'
        ? [{ id: 't1', name: 'Gadjian', format: 'csv' }, { id: 't2', name: 'Talenta', format: 'xlsx' }]
        : {
            site_id: 's1', period: params.period, lines: [line('g1'), line('g2')], recap_run_id: runId, rule_set_hash: 'h', overridden: false,
            totals: { guards: 2, base_hours: 16, overtime_hours: 1, night_hours: 0, holiday_hours: 0, allowance_rupiah: 50000, gross_rupiah: 50000 },
          },
    ),
  )
})

const override = () => screen.findByRole('button', { name: /^(Override|Koreksi)$/ })

async function openAndEdit() {
  await screen.findByText('Budi')
  fireEvent.click(await override())
  const dialog = await screen.findByRole('dialog')
  fireEvent.change(within(dialog).getByLabelText(/^Budi — (Gross|Gaji kotor)/), { target: { value: '3000000' } })
  fireEvent.change(within(dialog).getByRole('textbox'), { target: { value: 'agreed bonus' } })
  fireEvent.submit(dialog.querySelector('form')!)
}

describe('MonthlyPayrollReport', () => {
  it('shows a line per guard and the totals, and no override to HR', async () => {
    roles = ['hr']
    setup()
    expect(await screen.findByText('Budi')).toBeInTheDocument()
    expect(screen.getByRole('rowheader', { name: /\(2 / }).closest('tr')).toHaveTextContent(/50[.,]000/)
    expect(screen.queryByRole('button', { name: /^(Override|Koreksi)$/ })).toBeNull()
  })

  it('downloads the recap in the chosen vendor format, for admin, HR and supervisor only', async () => {
    downloadFile.mockResolvedValue(undefined)
    setup()
    await screen.findByRole('option', { name: /Talenta/ })
    fireEvent.change(screen.getByLabelText(/^(Export format|Format ekspor)$/), { target: { value: 't2' } })
    const button = screen.getByRole('button', { name: /^(Export|Ekspor)$/ })
    await waitFor(() => expect(button).toBeEnabled())
    fireEvent.click(button)
    const { period } = apiGet.mock.calls.find(([p]) => p === '/reports/payroll/monthly')![1]
    await waitFor(() =>
      expect(downloadFile).toHaveBeenCalledWith('/reports/payroll/export', { site_id: 's1', period, template_id: 't2' }, `payroll-${period}.xlsx`),
    )
    for (const [role, shown] of [['hr', 1], ['supervisor', 1], ['client-readonly', 0]] as const) {
      cleanup()
      roles = [role]
      setup()
      await screen.findByRole('rowheader', { name: /\(2 / })
      expect(screen.queryAllByRole('button', { name: /^(Export|Ekspor)$/ }), role).toHaveLength(shown)
    }
  })

  it('says which column does not add up when the server refuses the file', async () => {
    const config = { headers: new AxiosHeaders() }
    const body = JSON.stringify({ error: 'x', code: 'export_totals_mismatch', column: 'Gross Pay', expected: 50_000, got: 25_000 })
    const data = Object.assign(new Blob(), { text: () => Promise.resolve(body) }) // jsdom's Blob has no text()
    downloadFile.mockRejectedValue(new AxiosError('500', 'ERR_BAD_RESPONSE', config, {}, { status: 500, statusText: '', data, headers: {}, config } as AxiosResponse))
    setup()
    await screen.findByRole('option', { name: /Gadjian/ })
    const button = screen.getByRole('button', { name: /^(Export|Ekspor)$/ })
    await waitFor(() => expect(button).toBeEnabled())
    fireEvent.click(button)
    expect(await screen.findByText(/Gross Pay.*25[.,]000.*50[.,]000/, { selector: '[role=alert] p' })).toBeInTheDocument()
  })

  it('posts every line with the corrected figure and refetches the report', async () => {
    post.mockResolvedValue({ data: {} })
    setup()
    await openAndEdit()
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(post).toHaveBeenCalledWith('/reports/payroll/override', {
      recap_run_id: 'run-1', reason: 'agreed bonus', after_lines: [{ ...line('g1'), gross_rupiah: 3_000_000 }, line('g2')],
    })
    expect(reportCalls()).toBe(2)
  })

  it('keeps the run the admin looked at after a refusal, though the report behind is refreshed', async () => {
    post.mockRejectedValue(new Error('409'))
    setup()
    await screen.findByText('Budi')
    runId = 'run-2'
    await openAndEdit()
    expect(await screen.findByRole('alert')).toBeInTheDocument()
    await waitFor(() => expect(reportCalls()).toBe(2))
    fireEvent.submit(screen.getByRole('dialog').querySelector('form')!)
    await waitFor(() => expect(post).toHaveBeenCalledTimes(2))
    expect(post.mock.calls[1][1].recap_run_id).toBe('run-1')
  })
})
