// D-202: a revoked tablet has no "Aktifkan lagi"; the card says to pair it again. Editing an active tablet still saves.
export default async function ({ page, expect, openAs, shot, note, world }) {
  await openAs('admin', '/settings/locations/devices')
  await shot('devices before')

  const edit = page.getByRole('button', { name: 'Ubah — Tablet Lobby Sudirman' })
  await edit.click()
  const dialog = page.getByRole('dialog', { name: 'Ubah tablet — Tablet Lobby Sudirman' })
  await dialog.getByRole('textbox').first().fill('Tablet Lobby Sudirman 2')
  await dialog.getByRole('button', { name: 'Simpan' }).click()
  await expect(page.getByRole('status').getByText('Tersimpan.')).toBeVisible()
  await shot('renamed')

  await page.getByRole('button', { name: 'Cabut — Tablet Lobby Sudirman 2' }).click()
  await page.getByRole('dialog', { name: 'Cabut Tablet Lobby Sudirman 2?' }).getByRole('button', { name: 'Cabut' }).click()
  await expect(page.getByText('Dicabut (1)')).toBeVisible()
  await expect(page.getByText('Untuk memakainya lagi, pasangkan dengan "Pasangkan tablet baru".', { exact: false })).toBeVisible()
  await expect(page.getByRole('button', { name: /Aktifkan lagi/ })).toHaveCount(0)
  await page.getByText('Dicabut (1)').scrollIntoViewIfNeeded()
  await shot('revoked card without re-activate')

  const d = (await world()).devices.find((x) => x.name === 'Tablet Lobby Sudirman 2')
  expect(d?.status).toBe('revoked')
  note(`revoked tablet stored as ${d?.status}; no "Aktifkan lagi" button in the page`)
}
