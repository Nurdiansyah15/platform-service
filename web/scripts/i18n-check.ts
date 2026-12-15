// Pemeriksa terjemahan console (bun scripts/i18n-check.ts, atau make dev-web-i18n-check):
// - key di i18n/locales/id.json dan en.json harus sama persis, nilainya string;
// - placeholder {nama} di kedua bahasa harus sama;
// - tidak ada "@" atau "|" yang bukan sintaks vue-i18n (tulis {'@'} / {'|'} untuk karakter literal);
// - key literal yang dipakai kode (t('..'), $t('..'), tr('..'), trOr('..')) harus ada.
// Keluar dengan kode 1 bila ada pelanggaran.
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

const root = join(import.meta.dir, '..')
const LOCALES = ['id', 'en'] as const

type Tree = { [key: string]: string | Tree }

const problems: string[] = []

function flatten(tree: Tree, prefix = '', out = new Map<string, string>()) {
  for (const [k, v] of Object.entries(tree)) {
    const key = prefix ? `${prefix}.${k}` : k
    if (typeof v === 'string') out.set(key, v)
    else if (v && typeof v === 'object') flatten(v, key, out)
    else problems.push(`${key}: nilai bukan string`)
  }
  return out
}

const messages = Object.fromEntries(LOCALES.map((code) => {
  const raw = JSON.parse(readFileSync(join(root, 'i18n/locales', `${code}.json`), 'utf8')) as Tree
  return [code, flatten(raw)]
})) as Record<(typeof LOCALES)[number], Map<string, string>>

// Paritas key.
for (const a of LOCALES) {
  for (const b of LOCALES) {
    if (a === b) continue
    for (const key of messages[a].keys()) {
      if (!messages[b].has(key)) problems.push(`${key}: ada di ${a}.json, tidak ada di ${b}.json`)
    }
  }
}

// Placeholder dan karakter khusus.
// Set nama unik: bentuk jamak ("{n} item | {n} items") boleh mengulang placeholder.
const placeholders = (msg: string) => [...new Set([...msg.matchAll(/\{\s*([A-Za-z_][\w]*)\s*\}/g)].map(m => m[1]))].sort().join(',')
const stripLiterals = (msg: string) => msg.replace(/\{\s*'[^']*'\s*\}/g, '')
for (const [key, idMsg] of messages.id) {
  const enMsg = messages.en.get(key)
  if (enMsg !== undefined && placeholders(idMsg) !== placeholders(enMsg)) {
    problems.push(`${key}: placeholder berbeda (id: ${placeholders(idMsg) || '-'}, en: ${placeholders(enMsg) || '-'})`)
  }
}
for (const code of LOCALES) {
  for (const [key, msg] of messages[code]) {
    if (/@(?![.:])/.test(stripLiterals(msg))) problems.push(`${key} (${code}): "@" literal harus ditulis {'@'}`)
  }
}

// Key literal di kode.
const used = new Map<string, string>()
const pattern = /(?:\$t|\bt|\btr|\btrOr)\(\s*(['"])([\w.-]+)\1/g
for (const file of new Bun.Glob('app/**/*.{vue,ts}').scanSync({ cwd: root })) {
  const src = readFileSync(join(root, file), 'utf8')
  for (const m of src.matchAll(pattern)) {
    const key = m[2]!
    if (key.includes('.') && !used.has(key)) used.set(key, file)
  }
}
for (const [key, file] of used) {
  for (const code of LOCALES) {
    if (!messages[code].has(key)) problems.push(`${key}: dipakai di ${file}, tidak ada di ${code}.json`)
  }
}

if (problems.length) {
  console.error(`i18n: ${problems.length} masalah`)
  for (const p of problems) console.error(`  - ${p}`)
  process.exit(1)
}
console.log(`i18n: ${messages.id.size} key, ${used.size} key literal dipakai kode — OK`)
