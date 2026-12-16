// Reports: a client user downloads the proof pack and sees the status banner, without the
// kept copy and the bundle; a supervisor has all three and no banner (D-143). Demo mock only:
// the API rule is proven by backend/internal/integration/{client_view,proofpack}_test.go.
export default async function ({ page, expect, openAs, shot, note, download }) {
  const banner = page.getByRole('alert').filter({ hasText: /belum final|tidak lolos/ })
  await openAs('client-readonly', '/reports')
  await shot('client reports index')
  await page.locator('a[href="/reports?tab=proofpack"]').click()
  await expect(page.getByRole('button', { name: /^Unduh/ })).toHaveCount(1)
  await expect(banner).toHaveCount(0)
  note('file: ' + await download(() => page.getByRole('button', { name: /paket bukti \(PDF\)/i }).click()))
  await expect(banner).toContainText('belum final')
  await shot('client banner after download')
  await openAs('supervisor', '/reports?tab=proofpack')
  await expect(page.getByRole('button', { name: /^Unduh/ })).toHaveCount(3)
  await download(() => page.getByRole('button', { name: /paket bukti \(PDF\)/i }).click())
  await expect(page.getByRole('status').filter({ hasText: 'Berkas terakhir' })).toBeVisible()
  await expect(banner).toHaveCount(0)
  await shot('supervisor no banner')
}
