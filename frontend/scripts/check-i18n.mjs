// Lists the English source strings of the console that have no pt-BR translation.
// Usage: node scripts/check-i18n.mjs [path-prefix …]   (exit 1 when a string is missing)
// It reads every literal t('…') call and the label/l strings of the option lists that pages translate with t(x).
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const src = join(root, 'src')
const dict = {}
for (const f of readdirSync(join(src, 'locales'))) {
  if (f.startsWith('pt-BR')) Object.assign(dict, (await import(join(src, 'locales', f))).default)
}

function* files(dir) {
  for (const n of readdirSync(dir)) {
    const p = join(dir, n)
    if (statSync(p).isDirectory()) {
      if (n !== 'locales') yield* files(p)
    } else if (/\.(vue|js)$/.test(n)) yield p
  }
}

const unq = (q, s) => s.replace(new RegExp('\\\\' + q, 'g'), q).replace(/\\n/g, '\n')
const only = process.argv.slice(2)
const missing = new Map()
for (const f of files(src)) {
  const rel = relative(root, f)
  if (only.length && !only.some((p) => rel.startsWith(p))) continue
  const text = readFileSync(f, 'utf8')
  const found = []
  // t('…') and t("…") with a literal first argument
  for (const m of text.matchAll(/\bt\(\s*(['"])((?:\\.|(?!\1).)*)\1/gs)) found.push(unq(m[1], m[2]))
  // option lists and tabs whose labels a component translates: { label: '…' } and ['value', 'Label'] pairs
  for (const m of text.matchAll(/\blabel:\s*(['"])((?:\\.|(?!\1).)*)\1/g)) found.push(unq(m[1], m[2]))
  for (const m of text.matchAll(/\[\s*'[a-z_]*'\s*,\s*'([A-Z][^']*)'\s*(?:,[^\]]*)?\]/g)) found.push(m[1])
  for (const s of found) {
    if (!s.trim() || s in dict || !/[A-Za-z]/.test(s)) continue
    if (!missing.has(s)) missing.set(s, rel)
  }
}
// names that stay as they are in Portuguese
const keep = new Set([
  'English',
  'p50',
  'p95',
  'p99',
  'p95 (s)',
  'req/s',
  'jitter',
  'JUnit XML',
  'REST',
  'GraphQL',
  'JSON',
  'XML',
  'URL',
  'cURL',
  'HTTPie',
  'Go',
  'ALPN',
  'DNS',
  'SSE',
  'WebSocket',
  'OK',
])
const out = [...missing].filter(([s]) => !keep.has(s))
for (const [s, f] of out) console.log(`${f}: ${JSON.stringify(s)}`)
console.log(out.length ? `${out.length} strings without a pt-BR translation` : 'every string has a pt-BR translation')
process.exit(out.length ? 1 : 0)
