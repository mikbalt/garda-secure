// SOS card on a small phone (TAQ-154): at 390 and 375 px nothing in the card on
// the home page overlaps or is cut off at its edge, and the page header's icons
// stay on screen. Proof: measured boxes and a screenshot per width.
export default async function ({ page, expect, openAs, shot, note }) {
  for (const width of [390, 375]) {
    await page.setViewportSize({ width, height: 844 })
    await openAs('admin', '/')
    const card = page.getByRole('region', { name: 'Peringatan SOS' })
    await expect(card).toBeVisible()
    await shot(`sos card ${width}px`)
    const problems = await card.evaluate((section) => {
      const out = []
      const edge = section.getBoundingClientRect()
      const name = (el) => (el.getAttribute('aria-label') || el.textContent || el.tagName).trim().slice(0, 40)
      // Everything visible must sit inside the card.
      for (const el of section.querySelectorAll('button, a, h2, li p, li span, svg')) {
        const r = el.getBoundingClientRect()
        if (r.width === 0) continue
        if (r.left < edge.left - 0.5 || r.right > edge.right + 0.5) out.push(`cut off at the card edge: ${name(el)}`)
      }
      // In each row the text, the timer and the button must not overlap.
      for (const row of section.querySelectorAll('li')) {
        const parts = [...row.querySelectorAll('p span, p a, :scope > p, :scope > button')]
        for (let i = 0; i < parts.length; i++)
          for (let j = i + 1; j < parts.length; j++) {
            if (parts[i].contains(parts[j]) || parts[j].contains(parts[i])) continue
            const a = parts[i].getBoundingClientRect()
            const b = parts[j].getBoundingClientRect()
            if (a.width > 1 && b.width > 1 && a.left < b.right - 0.5 && b.left < a.right - 0.5 && a.top < b.bottom - 0.5 && b.top < a.bottom - 0.5)
              out.push(`overlap: "${name(parts[i])}" / "${name(parts[j])}"`)
          }
      }
      return out
    })
    const header = await page.locator('header').first().evaluate((h) =>
      [...h.querySelectorAll('button, a')]
        .filter((el) => el.getBoundingClientRect().width > 1 && el.getBoundingClientRect().right > window.innerWidth + 0.5)
        .map((el) => `cut off at the screen edge: ${(el.getAttribute('aria-label') || el.textContent).trim().slice(0, 40)}`)
    )
    problems.push(...header)
    note(`${width}px: ${problems.length ? problems.join('; ') : 'no overlap, nothing cut off'}`)
    expect(problems, `${width}px`).toEqual([])
  }
}
