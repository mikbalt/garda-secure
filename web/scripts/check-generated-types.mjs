// Contract gate (TAQ-104): a type generated from the Go models
// (src/types/generated.ts, backend/cmd/apigen) is re-exported, never written by
// hand again. Fails if a name exported from generated.ts is also declared as an
// `interface` or `type` in another src/types/*.ts file. The re-export
// `export type { X } from './generated'` is not a declaration and passes.
//   node scripts/check-generated-types.mjs   (CI: ci-web.yml)
import { readFileSync, readdirSync } from 'node:fs'
import path from 'node:path'

const dir = 'src/types'
const decl = /^\s*(?:export\s+)?(?:declare\s+)?(?:interface|type)\s+([A-Za-z_$][\w$]*)/
const generated = new Set(
  readFileSync(path.join(dir, 'generated.ts'), 'utf8')
    .split('\n')
    .map((l) => l.match(decl)?.[1])
    .filter(Boolean),
)

const errors = []
for (const file of readdirSync(dir).filter((f) => f.endsWith('.ts') && f !== 'generated.ts')) {
  readFileSync(path.join(dir, file), 'utf8')
    .split('\n')
    .forEach((l, i) => {
      const name = l.match(decl)?.[1]
      if (generated.has(name)) errors.push(`${dir}/${file}:${i + 1}: ${name} is generated; re-export it from './generated' instead`)
    })
}

if (errors.length) {
  console.error(errors.join('\n'))
  console.error(`check-generated-types: ${errors.length} hand-written copy(ies) of generated types.`)
  process.exit(1)
}
console.log(`check-generated-types: none of the ${generated.size} generated types is redeclared in ${dir}.`)
