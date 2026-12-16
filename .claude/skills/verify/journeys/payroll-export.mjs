// An admin downloads a payroll month in a vendor's format (TAQ-33 PR 4, D-136); HR reads the report without the export.
export default async function ({ page, expect, openAs, shot, note, download }) {
  await openAs('admin', '/')
  await page.getByRole('link', { name: 'Laporan Penggajian' }).click()
  const button = page.getByRole('button', { name: 'Ekspor', exact: true })
  await expect(button).toBeEnabled()
  await expect(page.locator('nav [aria-current="page"]')).toHaveText(['Laporan Penggajian'])
  await shot('export controls')
  note('csv: ' + (await download(() => button.click())))
  await page.getByLabel('Format ekspor').selectOption({ label: 'Talenta monthly payroll (XLSX)' })
  await shot('talenta chosen')
  note('xlsx: ' + (await download(() => button.click())))
  await openAs('hr', '/reports/payroll')
  await expect(page.locator('tfoot')).toBeVisible()
  expect(await page.getByRole('button', { name: 'Ekspor', exact: true }).count()).toBe(0)
  await shot('hr without export')
}
