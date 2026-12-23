// TAQ-158 (D-196, D-200): a supervisor pairs a guard's own phone from Satpam.
// The demo phone "scans" 4 s after the QR opens; Setujui gives "Terpasang".
// A guard without a PIN cannot be approved.
export default async function ({ page, expect, openAs, shot, note }) {
  await openAs('supervisor', '/guards')
  const withPin = page.getByRole('button', { name: /^Pasang HP satpam — / }).first()
  const name = (await withPin.getAttribute('aria-label')).replace('Pasang HP satpam — ', '')
  await shot('guards list as supervisor')
  await withPin.click()
  const dialog = page.getByRole('dialog', { name: `Pasang HP ${name}` })
  await expect(dialog.getByRole('img', { name: 'QR pemasangan' })).toBeVisible()
  await expect(dialog.getByText('Pasang HP ini untuk patroli', { exact: false })).toBeVisible()
  await shot('guard QR open')
  await expect(dialog.getByText('Chrome, Android 14 baru saja memindai')).toBeVisible({ timeout: 10_000 })
  await shot('phone scanned')
  await dialog.getByRole('button', { name: 'Setujui' }).click()
  await expect(dialog.getByText('Terpasang.')).toBeVisible()
  await expect(dialog.getByText(`membukanya dengan PIN`, { exact: false })).toBeVisible()
  await shot('phone paired')
  await dialog.getByRole('button', { name: 'Selesai' }).click()
  note(`paired the phone of ${name}`)

  // Hendra Saputra has no PIN in the demo: Setujui stays disabled.
  await page.getByRole('button', { name: 'Pasang HP satpam — Hendra Saputra' }).click()
  const noPin = page.getByRole('dialog', { name: 'Pasang HP Hendra Saputra' })
  await expect(noPin.getByText('Satpam ini belum punya PIN', { exact: false })).toBeVisible({ timeout: 10_000 })
  await expect(noPin.getByRole('button', { name: 'Setujui' })).toBeDisabled()
  await shot('no PIN: Setujui disabled')
  note('a guard without a PIN cannot be approved')
}
