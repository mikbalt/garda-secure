// TAQ-158 (D-196, D-200): a supervisor pairs a guard's own phone from Satpam.
// "HP satpam" opens the guard's phone list; "Pasang HP baru" opens the QR. The demo
// phone "scans" 4 s after the QR opens; Setujui gives "Terpasang", and the list shows
// it Aktif. "Lepas HP" revokes it. A guard without a PIN cannot be approved.
export default async function ({ page, expect, openAs, shot, note, quiet }) {
  await openAs('supervisor', '/guards')
  const button = page.getByRole('button', { name: /^HP satpam — / }).first()
  const name = (await button.getAttribute('aria-label')).replace('HP satpam — ', '')
  await shot('guards list as supervisor')
  await button.click()
  const list = page.getByRole('dialog', { name: `HP ${name}` })
  await expect(list.getByText('Belum ada HP yang dipasang.')).toBeVisible()
  await shot('phone list empty')
  await list.getByRole('button', { name: 'Pasang HP baru' }).click()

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

  // Back on the list: the new phone is active; "Lepas HP" revokes it.
  await expect(list.getByText('Aktif', { exact: true })).toBeVisible()
  await shot('phone list with the active phone')
  await list.getByRole('button', { name: 'Lepas HP — Chrome, Android 14' }).click()
  const confirm = page.getByRole('dialog', { name: 'Lepas HP' })
  await expect(confirm.getByText('tidak bisa dipakai lagi', { exact: false })).toBeVisible()
  await quiet()
  await shot('revoke confirm')
  await confirm.getByRole('button', { name: 'Lepas HP' }).click()
  await expect(list.getByText('Dilepas', { exact: true })).toBeVisible()
  await expect(list.getByRole('button', { name: /^Lepas HP/ })).toHaveCount(0)
  await shot('phone revoked')
  note('Lepas HP marks the phone Dilepas and removes the button')
  await list.getByRole('button', { name: 'Tutup' }).click()

  // Hendra Saputra has no PIN in the demo: Setujui stays disabled.
  await page.getByRole('button', { name: 'HP satpam — Hendra Saputra' }).click()
  await page.getByRole('dialog', { name: 'HP Hendra Saputra' }).getByRole('button', { name: 'Pasang HP baru' }).click()
  const noPin = page.getByRole('dialog', { name: 'Pasang HP Hendra Saputra' })
  await expect(noPin.getByText('Satpam ini belum punya PIN', { exact: false })).toBeVisible({ timeout: 10_000 })
  await expect(noPin.getByRole('button', { name: 'Setujui' })).toBeDisabled()
  await shot('no PIN: Setujui disabled')
  note('a guard without a PIN cannot be approved')
}
