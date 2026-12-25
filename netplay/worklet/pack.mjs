// Makes stars-net.bundle, prebuilds/ and THIRD_PARTY_LICENSES from index.js and
// the pinned packages:  npm ci --ignore-scripts && npm run pack
//
// Bare cannot load native addons from inside a bundle, so they are kept as
// files in prebuilds/<system>/<package>.bare. tools/fetch_bare.go puts those of
// one system where the bundle looks for them.
import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const here = path.dirname(fileURLToPath(import.meta.url))
process.chdir(here)

const hosts = Object.keys(JSON.parse(fs.readFileSync('bare-runtime-pin.json')).hosts)
const out = fs.mkdtempSync(path.join(os.tmpdir(), 'stars-net-'))
try {
  const args = ['node_modules/bare-pack/bin.js', '--base', './', '--offload-addons', '--out', path.join(out, 'stars-net.bundle')]
  for (const host of hosts) args.push('--host', host)
  execFileSync(process.execPath, [...args, 'index.js'], { stdio: 'inherit' })
  fs.copyFileSync(path.join(out, 'stars-net.bundle'), 'stars-net.bundle')

  fs.rmSync('prebuilds', { recursive: true, force: true })
  for (const name of fs.readdirSync(path.join(out, 'node_modules'))) {
    for (const host of hosts) {
      fs.mkdirSync(path.join('prebuilds', host), { recursive: true })
      fs.copyFileSync(
        path.join(out, 'node_modules', name, 'prebuilds', host, name + '.bare'),
        path.join('prebuilds', host, name + '.bare'))
    }
  }
} finally {
  fs.rmSync(out, { recursive: true, force: true })
}

// A bundle begins with a line with a length and a line with its JSON header.
const bundle = fs.readFileSync('stars-net.bundle')
const eol = bundle.indexOf(10)
const { files } = JSON.parse(bundle.subarray(eol + 1, bundle.indexOf(10, eol + 1)))
const modules = new Set()
for (const file of Object.keys(files)) {
  const m = /^(\/.*node_modules\/(?:@[^/]+\/)?[^/]+)\//.exec(file)
  if (m) modules.add(m[1])
}

let text = 'The network play program stars-net.bundle and its native addons contain these packages.\n'
for (const dir of [...modules].sort()) {
  const p = JSON.parse(fs.readFileSync(path.join(here, dir, 'package.json')))
  if (!['MIT', 'Apache-2.0', 'ISC'].includes(p.license)) throw new Error(`${p.name}: licence ${p.license}`)
  const own = fs.readdirSync(path.join(here, dir)).filter((f) => /^(licen[cs]e|notice)/i.test(f)).sort()
  text += `\n${'='.repeat(72)}\n${p.name} ${p.version} (${p.license})\n`
  const from = p.repository?.url ?? p.repository ?? p.homepage
  if (from) text += `${from}\n`
  if (own.length === 0) console.error(`${p.name}: no licence file in the package`)
  for (const f of own) text += `\n${fs.readFileSync(path.join(here, dir, f), 'utf8').trim()}\n`
}
fs.writeFileSync('THIRD_PARTY_LICENSES', text)
console.log(`${modules.size} packages, ${hosts.length} systems`)
