// The Configuration form's pure parts (decision 0040): config.toml keys,
// Go date layouts, and the code block languages.

import type { ConfigView } from './api'

/** isSet: config.toml sets key (else its default applies). */
export function isSet(v: ConfigView | null | undefined, key: string): boolean {
  return !!v?.set?.includes(key)
}

const months = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December']
const days = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']
const pad = (n: number, w = 2, c = '0') => String(n).padStart(w, c)

// The tokens of a Go time layout, longest first so "January" wins over "Jan".
const tokens: [string, (d: Date) => string][] = [
  ['January', (d) => months[d.getMonth()]],
  ['Monday', (d) => days[d.getDay()]],
  ['2006', (d) => pad(d.getFullYear(), 4)],
  ['Jan', (d) => months[d.getMonth()].slice(0, 3)],
  ['Mon', (d) => days[d.getDay()].slice(0, 3)],
  ['MST', () => ''],
  ['002', (d) => pad(dayOfYear(d), 3)],
  ['__2', (d) => pad(dayOfYear(d), 3, ' ')],
  ['01', (d) => pad(d.getMonth() + 1)],
  ['02', (d) => pad(d.getDate())],
  ['_2', (d) => pad(d.getDate(), 2, ' ')],
  ['06', (d) => pad(d.getFullYear() % 100)],
  ['15', (d) => pad(d.getHours())],
  ['03', (d) => pad(d.getHours() % 12 || 12)],
  ['04', (d) => pad(d.getMinutes())],
  ['05', (d) => pad(d.getSeconds())],
  ['PM', (d) => (d.getHours() < 12 ? 'AM' : 'PM')],
  ['pm', (d) => (d.getHours() < 12 ? 'am' : 'pm')],
  ['1', (d) => String(d.getMonth() + 1)],
  ['2', (d) => String(d.getDate())],
  ['3', (d) => String(d.getHours() % 12 || 12)],
  ['4', (d) => String(d.getMinutes())],
  ['5', (d) => String(d.getSeconds())],
]

function dayOfYear(d: Date): number {
  return Math.round((Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()) - Date.UTC(d.getFullYear(), 0, 1)) / 864e5) + 1
}

/** goFormat writes d with a Go time layout ("02.01.2006"), for a preview. */
export function goFormat(layout: string, d: Date): string {
  let out = ''
  let i = 0
  outer: while (i < layout.length) {
    for (const [tok, f] of tokens) {
      if (layout.startsWith(tok, i)) {
        out += f(d)
        i += tok.length
        continue outer
      }
    }
    out += layout[i++]
  }
  return out
}

/** splitCommand splits a command line into words; quotes group words. */
export function splitCommand(s: string): string[] {
  const out: string[] = []
  let cur = ''
  let quote = ''
  let word = false
  for (const c of s) {
    if (quote) {
      if (c === quote) quote = ''
      else cur += c
    } else if (c === '"' || c === "'") {
      quote = c
      word = true
    } else if (/\s/.test(c)) {
      if (word) out.push(cur)
      cur = ''
      word = false
    } else {
      cur += c
      word = true
    }
  }
  if (word) out.push(cur)
  return out
}

/** joinCommand writes words as a command line, quoting the ones with spaces. */
export function joinCommand(words: string[]): string {
  return words.map((w) => (w === '' || /[\s"']/.test(w) ? (w.includes('"') ? `'${w}'` : `"${w}"`) : w)).join(' ')
}

/** A language of code blocks, as the form lists it. */
export interface Language {
  name: string
  command: string[] // [] = off
  /** default: built in; changed: the file replaces the built-in one; added: only in the file. */
  source: 'default' | 'changed' | 'added'
  off: boolean
}

/** languages merges the built-in languages with the file's, by name. */
export function languages(v: ConfigView | null | undefined): Language[] {
  if (!v) return []
  const out: Language[] = []
  const defs = v.default_languages ?? {}
  const file = v.languages ?? {}
  for (const name of new Set([...Object.keys(defs), ...Object.keys(file)])) {
    const own = file[name]
    const def = defs[name]
    const command = own ?? def ?? []
    out.push({
      name,
      command,
      source: own === undefined ? 'default' : def === undefined ? 'added' : 'changed',
      off: command.length === 0,
    })
  }
  return out.sort((a, b) => a.name.localeCompare(b.name))
}

/** validLanguage: a name a "<language> run" block can use. */
export function validLanguage(name: string): boolean {
  return /^[a-z0-9_+-]{1,32}$/.test(name)
}

/** The [defaults] keys and the purposes of the Collections page. */
export const defaultKeys: Record<string, string> = {
  notebook: 'notebook',
  event: 'calendar',
  task: 'task_list',
  journal: 'journal',
  contact: 'addressbook',
}

/** zones lists the time zones the system knows, for suggestions. */
export function zones(): string[] {
  try {
    const list = (Intl as unknown as { supportedValuesOf?: (k: string) => string[] }).supportedValuesOf?.('timeZone') ?? []
    return list.includes('UTC') ? list : ['UTC', ...list]
  } catch {
    return ['UTC']
  }
}
