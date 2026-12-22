// "Rekap jam kerja" (D-190): an admin opens it from the nav, picks a period and downloads the CSV;
// the file is Indonesian Excel's (BOM, `;`, DD/MM/YYYY, decimal comma). A client user does not get the page.
import fs from 'node:fs'
import path from 'node:path'

export default async function ({ page, expect, openAs, shot, note, download, evidenceDir }) {
  await openAs('admin', '/')
  await page.getByRole('link', { name: 'Rekap jam kerja' }).click()
  await expect(page.locator('nav [aria-current="page"]')).toHaveText(['Rekap jam kerja'])
  await expect(page.getByText(/Gaji kotor/i)).toHaveCount(0)
  await page.getByRole('button', { name: '7 hari' }).click()
  const button = page.getByRole('button', { name: 'Unduh CSV' })
  await expect(button).toBeEnabled()
  await shot('timesheet last 7 days')
  const file = await download(() => button.click())
  const text = fs.readFileSync(path.join(evidenceDir, file), 'utf8')
  expect(text.charCodeAt(0)).toBe(0xfeff)
  const lines = text.slice(1).split('\r\n')
  expect(lines[0]).toBe('pegawai;tanggal;jam_masuk;jam_keluar;jam_kerja;catatan')
  expect(lines[1]).toMatch(/^[^;]+;\d{2}\/\d{2}\/\d{4};(\d{2}:\d{2})?;(\d{2}:\d{2})?;\d+(,\d+)?;/)
  note(`${file}: ${lines.length - 2} rows; first lines:\n${lines.slice(0, 6).join('\n')}`)
  await openAs('client-readonly', '/')
  await expect(page.getByRole('link', { name: 'Rekap jam kerja' })).toHaveCount(0)
}
