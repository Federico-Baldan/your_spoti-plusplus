// Run after "vite build": Vite lists the licences of the bundled JavaScript
// packages (build.license). Packages that only reach the bundle through a CSS
// @import (styles, the font) are added here. The image ships the result.
import { appendFileSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'

const list = 'dist/.vite/license.md'
statSync(list) // fails when Vite did not write the list

const packages = new Set()
for (const file of readdirSync('src', { recursive: true })) {
  if (!file.endsWith('.css')) continue
  for (const [, spec] of readFileSync(join('src', file), 'utf8').matchAll(/@(?:import|plugin)\s+["']([^."'/][^"']*)["']/g)) {
    const parts = spec.split('/')
    packages.add(spec.startsWith('@') ? parts.slice(0, 2).join('/') : parts[0])
  }
}

for (const name of [...packages].sort()) {
  const dir = join('node_modules', name)
  const file = readdirSync(dir).find((f) => /^(licen[cs]e|copying)([-._].*)?$/i.test(f))
  if (!file) throw new Error(`${name}: no licence file`)
  const { version } = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8'))
  appendFileSync(list, `\n## ${name} - ${version} (stylesheet)\n\n${readFileSync(join(dir, file), 'utf8').trim()}\n`)
}
