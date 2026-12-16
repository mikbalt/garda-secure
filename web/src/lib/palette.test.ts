import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { compile } from 'tailwindcss'
import { expect, it } from 'vitest'
import tailwind from '../../tailwind.config'

// Compiles src/index.css with the real Tailwind config and follows each status class to its
// final value: the Tailwind 4 upgrade turned the whole red/amber/... palette into NaN unnoticed.
const root = resolve(__dirname, '../..')
const read = (path: string) => readFileSync(resolve(root, path), 'utf8')

const STATUS = ['red', 'amber', 'emerald', 'orange', 'violet', 'indigo', 'sky', 'teal', 'cyan', 'rose', 'green']
const classes = [...STATUS.map((p) => `bg-${p}-50`), 'bg-ok-bg', 'bg-warn-bg', 'bg-overdue-bg', 'bg-danger-bg', 'bg-sos']

const { build } = await compile(read('src/index.css'), {
  base: root,
  loadStylesheet: async (id) => ({ path: id, base: root, content: id === 'tailwindcss' ? read('node_modules/tailwindcss/index.css') : '' }),
  loadModule: async (id) => ({ path: id, base: root, module: tailwind }),
})
const css = build(classes)

it.each(classes)('%s resolves to a real colour in every theme', (name) => {
  const value = css.match(new RegExp(`\\.${name} \\{\\s*background-color: ([^;]+);`))?.[1] ?? ''
  const variable = value.match(/var\((--[\w-]+)\)/)?.[1]
  const themes = [...css.matchAll(new RegExp(`^\\s*${variable}: ([^;]+);`, 'gm'))].map((m) => m[1])
  expect(themes.length).toBeGreaterThanOrEqual(2) // light and dark
  for (const v of themes) {
    expect(value.replace(`var(${variable})`, v)).toMatch(/^(rgb\(\d+ \d+ \d+ \/ 1\)|oklch\([\d.]+% [\d.]+ [\d.]+\))$/)
  }
})
