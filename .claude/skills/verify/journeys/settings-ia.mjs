// Settings buckets (D-192): four left-nav buckets with pages as tabs, and old
// /settings?tab= links landing on their new page.
export default async function ({ page, expect, openAs, goto, shot, note, quiet }) {
  const nav = page.getByRole('navigation', { name: 'Pengaturan' })
  const bucket = (name) => nav.getByRole('button', { name: new RegExp(`^${name}`) }).last()
  const path = () => new URL(page.url()).pathname + new URL(page.url()).search

  await openAs('admin', '/settings')
  await expect(page).toHaveURL(/\/settings\/locations\/sites$/)
  await quiet()
  await shot('admin lokasi dan perangkat')
  for (const [name, url, tab] of [
    ['Peringatan', '/settings/alerts/rules', 'Riwayat notifikasi'],
    ['Perusahaan', '/settings/company/clients', null],
    ['Sistem', '/settings/system/platform', null],
    ['Lokasi & Perangkat', '/settings/locations/sites', 'Tablet'],
  ]) {
    await bucket(name).click()
    await expect(page).toHaveURL(new RegExp(url.replace(/\//g, '\\/') + '$'))
    await expect(bucket(name)).toHaveAttribute('aria-current', 'page')
    await quiet()
    await shot(`admin bucket ${name}`)
    if (tab) {
      await page.getByRole('tab', { name: tab }).click()
      await quiet()
      await shot(`admin ${name} tab ${tab}`)
    }
  }
  note(`admin sees ${await nav.locator('ul').last().getByRole('button').count()} buckets`)

  for (const [old, want] of [
    ['/settings?tab=devices', '/settings/locations/devices'],
    ['/settings?tab=log', '/settings/alerts/log'],
    ['/settings?tab=clients', '/settings/company/clients'],
    ['/settings?tab=backups', '/settings/system/platform'],
    ['/settings?tab=payroll', '/settings/locations/sites'],
  ]) {
    await goto(old)
    await expect.poll(path).toBe(want)
    note(`admin ${old} -> ${path()}`)
  }
  await goto('/settings?tab=rules&new=1')
  await expect.poll(path).toBe('/settings/alerts/rules')
  await expect(page.getByRole('dialog')).toBeVisible()
  await quiet()
  await shot('admin old rules new=1 link opens the add dialog')
  note('admin /settings?tab=rules&new=1 -> /settings/alerts/rules with the add dialog open')

  await openAs('platform-admin', '/settings')
  await expect(page).toHaveURL(/\/settings\/alerts\/channels$/)
  await quiet()
  await shot('platform-admin lands on kanal pengiriman')
  await bucket('Sistem').click()
  await expect(page.getByRole('tab', { name: 'Alert operasional', exact: true })).toBeVisible()
  await quiet()
  await shot('platform-admin sistem tabs')
  for (const [old, want] of [
    ['/settings?tab=system', '/settings/system/status'],
    ['/settings?tab=opslog', '/settings/system/opslog'],
    ['/settings?tab=channels', '/settings/alerts/channels'],
  ]) {
    await goto(old)
    await expect.poll(path).toBe(want)
    note(`platform-admin ${old} -> ${path()}`)
  }
  await quiet()
  await shot('platform-admin old system link')
}
