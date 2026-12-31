// The setup checklist was merged into the wizard: /setup lands on /setup/wizard,
// the sidebar has one setup entry, and the wizard ends with the alert and shift steps.
export default async function ({ page, expect, openAs, goto, shot, note, settle }) {
  // Gudang Cikarang has a guard without a PIN: the sidebar card, the dashboard strip and the
  // wizard all name the same next step (the checklist said 5/6 while the wizard said "selesai").
  await openAs('admin', '/')
  await expect(page.locator('#app-sidebar').getByRole('link', { name: /Lanjutkan setup/ })).toHaveAttribute('href', '/setup/wizard')
  await expect(page.getByRole('main').getByRole('link', { name: 'Berikutnya: Satpam dan PIN' })).toBeVisible()
  await shot('dashboard names the next wizard step')

  await goto('/setup')
  await expect(page).toHaveURL(/\/setup\/wizard$/)
  await expect(page.getByRole('heading', { level: 1, name: 'Pengaturan terpandu' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Panduan pengaturan' })).toHaveCount(0)
  await expect(page.getByRole('navigation').getByRole('link', { name: 'Pengaturan terpandu' })).toBeVisible()
  await expect(page.getByRole('button', { name: /Satpam dan PIN/ })).toHaveAttribute('aria-expanded', 'true')
  await expect(page.getByText(/Pengaturan selesai/)).toHaveCount(0)
  note(`/setup redirected to ${new URL(page.url()).pathname}; the wizard opens at Satpam dan PIN`)
  await shot('wizard after opening /setup')

  for (const [step, cta, to] of [
    ['Atur peringatan', 'Atur peringatan', '/settings/alerts/rules?new=1'],
    ['Susun jadwal shift', 'Buat jadwal', '/schedules?tab=templates&new=1'],
  ]) {
    await page.getByRole('button', { name: new RegExp(step) }).click()
    const link = page.getByRole('main').getByRole('link', { name: cta })
    await expect(link).toHaveAttribute('href', to)
    await shot(`step ${step}`)
    note(`step "${step}" renders; its button opens ${to}`)
  }

  await page.getByRole('main').getByRole('link', { name: 'Buat jadwal' }).click()
  await settle()
  await expect(page.getByRole('dialog')).toBeVisible()
  await shot('shift pattern form opened from the wizard')
}
