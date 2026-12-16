// Vendor overview (D-142): a supervisor sees every location, the worst first, and
// opens the incidents of one. Proof: the counts, the location picked on the page
// behind a count, and that HR and a client get neither the menu item nor the page.
export default async function ({ page, expect, openAs, shot, note }) {
  const menu = page.getByRole('navigation', { name: 'Navigasi utama' }).getByRole('link', { name: 'Semua lokasi' })
  await openAs('supervisor', '/overview')
  await expect(page.getByRole('heading', { level: 1, name: /Semua lokasi/ })).toContainText('2 lokasi')
  const table = page.getByRole('table')
  await expect(table.getByRole('row')).toHaveCount(3)
  await shot('overview')

  const link = table.getByRole('link', { name: /^Insiden terbuka: \d+ — / }).last()
  const site = (await link.getAttribute('aria-label')).split(' — ')[1]
  await link.click()
  await expect(page).toHaveURL(/\/incidents$/)
  await expect(page.getByRole('button', { name: /^Ganti lokasi/ })).toHaveAccessibleName(new RegExp(site))
  await shot('incidents of the chosen location')
  note(`the count opened the incidents of ${site}`)

  for (const role of ['hr', 'client-readonly']) {
    await openAs(role, '/overview')
    await expect(page.getByRole('heading', { level: 1, name: /Semua lokasi/ })).toHaveCount(0)
    await expect(menu).toHaveCount(0)
    await shot(`${role} is refused`)
  }
  note('hr and client-readonly are refused and have no menu item')
}
