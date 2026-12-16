import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { AxiosError, AxiosHeaders, type AxiosResponse } from 'axios'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { I18nProvider } from '../../../i18n/I18nProvider'
import { ToastProvider } from '../../../components/toast/ToastProvider'
import { TemplatesList } from './TemplatesList'
import type { Site } from '../../../types'

const apiGet = vi.fn()
const post = vi.fn()
const put = vi.fn()
const del = vi.fn()
vi.mock('../../../api/client', async (original) => ({
  ...(await original<typeof import('../../../api/client')>()),
  apiGet: (...a: unknown[]) => apiGet(...a),
  default: { post: (...a: unknown[]) => post(...a), put: (...a: unknown[]) => put(...a), delete: (...a: unknown[]) => del(...a) },
}))
vi.mock('../../../config', () => ({ config: { apiUrl: '/api/v1', demo: false, realms: [] } }))

const gadjian = { id: 'b1', name: 'Gadjian', format: 'csv', is_bundled: true, column_mapping: [{ our_field: 'gross_rupiah', their_column: 'Total Kotor' }, { our_field: 'guard_name', their_column: 'Nama' }] }
const own = { id: 't1', client_id: 'c1', name: 'Acme', format: 'xlsx', is_bundled: false, column_mapping: [{ our_field: 'guard_name', their_column: 'Petugas' }] }

async function setup(client: Partial<Site> = { client_org_id: 'c1' }) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <I18nProvider>
        <ToastProvider>
          <TemplatesList site={{ id: 's1', name: 'Gate A', ...client } as Site} />
        </ToastProvider>
      </I18nProvider>
    </QueryClientProvider>,
  )
  await screen.findByText('Gadjian')
}
const click = (name: string | RegExp) => fireEvent.click(screen.getByRole('button', { name }))
const input = (name: string | RegExp) => screen.getByRole<HTMLInputElement>('textbox', { name })
const preview = () => within(screen.getByRole('list', { name: 'Urutan kolom di berkas' })).getAllByRole('listitem').map((x) => x.textContent)

beforeEach(() => {
  cleanup()
  for (const f of [apiGet, post, put, del]) f.mockReset().mockResolvedValue({})
  apiGet.mockResolvedValue([gadjian, own])
})

describe('payroll export templates', () => {
  it('clones a bundled template with its columns and posts it for the client', async () => {
    await setup()
    click('Salin — Gadjian')
    expect(input(/^Nama/).value).toBe('Salinan Gadjian')
    expect(input('Satpam').value).toBe('Nama')
    expect(preview()).toEqual(['Total Kotor', 'Nama'])

    fireEvent.change(input('Satpam'), { target: { value: 'Petugas' } })
    fireEvent.change(input('Jam malam'), { target: { value: 'Malam' } })
    expect(preview()).toEqual(['Total Kotor', 'Petugas', 'Malam'])
    click('Simpan')
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(post).toHaveBeenCalledWith('/payroll/export-templates', {
      client_id: 'c1', name: 'Salinan Gadjian', format: 'csv',
      column_mapping: [
        { our_field: 'gross_rupiah', their_column: 'Total Kotor' },
        { our_field: 'guard_name', their_column: 'Petugas' },
        { our_field: 'night_hours', their_column: 'Malam' },
      ],
    })
    expect(put).not.toHaveBeenCalled()
  })

  it('updates an own template without its format, and leaves emptied columns out', async () => {
    await setup()
    click('Ubah — Acme')
    for (const r of screen.getAllByRole('radio')) expect(r).toBeDisabled()
    expect(screen.getByRole('radio', { name: 'XLSX' })).toBeChecked()
    fireEvent.change(input('Satpam'), { target: { value: ' ' } })
    fireEvent.change(input('ID karyawan'), { target: { value: 'NIK' } })
    click('Simpan')
    await waitFor(() => expect(put).toHaveBeenCalledWith('/payroll/export-templates/t1', { name: 'Acme', column_mapping: [{ our_field: 'employee_id', their_column: 'NIK' }] }))
    expect(post).not.toHaveBeenCalled()
  })

  it('offers no edit or delete on a bundled template', async () => {
    await setup()
    const row = within(screen.getByRole('row', { name: /Gadjian/ }))
    expect(row.getAllByRole('button').map((b) => b.getAttribute('aria-label'))).toEqual(['Salin — Gadjian'])
  })

  it('shows why an exported template cannot be deleted', async () => {
    del.mockRejectedValue(
      new AxiosError('x', 'ERR', undefined, {}, { status: 409, data: { code: 'template_in_use' }, headers: {}, config: { headers: new AxiosHeaders() }, statusText: '' } as AxiosResponse),
    )
    await setup()
    click('Hapus — Acme')
    click('Hapus')
    expect(await within(screen.getByRole('dialog')).findByRole('alert')).toHaveTextContent(/audit ekspor/)
    expect(del).toHaveBeenCalledWith('/payroll/export-templates/t1')
  })

  it('is read-only for a location without a client company', async () => {
    await setup({})
    expect(screen.queryAllByRole('button')).toEqual([])
    expect(screen.getByText(/belum punya perusahaan klien/)).toBeInTheDocument()
  })
})
