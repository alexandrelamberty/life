// The Contacts screen's pure parts (v0.9 phase H, decision 0102): avatars,
// letters and the A–Z rail, the filters, the line under a name, typed
// values, the birthday countdown, addresses and map links, and the pairs
// the user said are not duplicates.

import type { Contact, ContactSummary, ContactValue } from './api'
import { defaultColor } from './colors'

/** A postal address of a contact (a vCard ADR). */
export type Address = NonNullable<Contact['addresses']>[number]

/** fold lower-cases s and removes its accents: Élodie → elodie. */
export function fold(s: string): string {
  return s.normalize('NFD').replace(/\p{Mn}/gu, '').toLowerCase()
}

/** initials are the first letters of a name's first two words: RD. */
export function initials(name: string): string {
  const words = name.split(/[\s,.;:()&/-]+/u).filter((w) => /\p{L}|\p{N}/u.test(w))
  return words
    .slice(0, 2)
    .map((w) => [...w.replace(/^[^\p{L}\p{N}]+/u, '')][0] ?? '')
    .join('')
    .toUpperCase()
}

/** avatarColor is a contact's avatar colour: a palette colour from its ID,
 * the same on every device. */
export const avatarColor = (id: string) => defaultColor(id)

/** The A–Z rail: the letters, then # for names that start with no letter. */
export const railLetters = [...'ABCDEFGHIJKLMNOPQRSTUVWXYZ', '#']

/** letterOf is the rail letter of a name: its first letter without accent, or #. */
export function letterOf(name: string): string {
  const c = fold(name.trim()).charAt(0).toUpperCase()
  return c >= 'A' && c <= 'Z' ? c : '#'
}

/** sortContacts sorts by letter (# last), then by name in the locale. */
export function sortContacts<T extends { name: string }>(list: T[], locale = 'en'): T[] {
  const rank = (l: string) => (l === '#' ? 1 : 0)
  return [...list].sort((a, b) => {
    const la = letterOf(a.name)
    const lb = letterOf(b.name)
    return rank(la) - rank(lb) || la.localeCompare(lb) || a.name.localeCompare(b.name, locale, { sensitivity: 'base' })
  })
}

export interface LetterGroup<T> {
  letter: string
  rows: T[]
}

/** byLetter groups sorted contacts under their letters. */
export function byLetter<T extends { name: string }>(sorted: T[]): LetterGroup<T>[] {
  const out: LetterGroup<T>[] = []
  for (const c of sorted) {
    const l = letterOf(c.name)
    if (out.at(-1)?.letter !== l) out.push({ letter: l, rows: [] })
    out.at(-1)!.rows.push(c)
  }
  return out
}

/** jumpLetter is where a click on a rail letter goes: that letter, else
 * the next one with contacts, else the last one; '' when there is none. */
export function jumpLetter(letter: string, present: string[]): string {
  const i = railLetters.indexOf(letter)
  return railLetters.slice(i).find((l) => present.includes(l)) ?? present.at(-1) ?? ''
}

/** A filter of the list: every contact, the starred ones, or one address book. */
export type ContactFilter = { kind: 'all' } | { kind: 'starred' } | { kind: 'book'; slug: string }

export function filterContacts(list: ContactSummary[], f: ContactFilter): ContactSummary[] {
  if (f.kind === 'starred') return list.filter((c) => c.starred)
  if (f.kind === 'book') return list.filter((c) => c.book === f.slug)
  return list
}

/** subtitle is the one line under a name: the company, else the phone,
 * else the e-mail address; never several joined. */
export function subtitle(c: Pick<ContactSummary, 'org' | 'phone' | 'email'>): string {
  return c.org || c.phone || c.email || ''
}

// i18n: contacts.type.*
/** typeKey is the translation key of a value's type ('' when the type is
 * not one the app names: show it as written). An e-mail's home is personal. */
export function typeKey(type: string, kind: 'phone' | 'email'): string {
  const t = type.toLowerCase()
  if (kind === 'email' && t === 'home') return 'contacts.type.personal'
  return ['cell', 'home', 'work', 'fax', 'other', 'pager'].includes(t) ? `contacts.type.${t}` : ''
}

/** The types the form offers, per kind. */
export const phoneTypes = ['cell', 'home', 'work', 'fax', 'other']
export const emailTypes = ['home', 'work', 'other']

/** primaryIndex is the index of the preferred value, else 0; -1 when empty. */
export function primaryIndex(vs: ContactValue[]): number {
  if (!vs.length) return -1
  const i = vs.findIndex((v) => v.pref)
  return i < 0 ? 0 : i
}

/** setPrimary makes value i the only preferred one. */
export function setPrimary(vs: ContactValue[], i: number): ContactValue[] {
  return vs.map((v, j) => ({ ...v, pref: j === i }))
}

/** dial is a phone number as a tel: link wants it: digits, + * #, no spaces. */
export function dial(p: string): string {
  return p.replace(/[^\d+*#,;]/g, '')
}

export interface Birthday {
  month: number // 1–12
  day: number
  year: number // 0 when unknown
  next: Date // the next birthday, today included
  days: number // until next: 0 = today
  turns: number // the age on the next birthday; 0 when the year is unknown
}

/** birthday reads a birthday (1979-03-03, or --03-03 without a year) and
 * counts down to the next one from today. 29 February falls on the 28th
 * in other years. null when the date does not read. */
export function birthday(date: string, today: Date): Birthday | null {
  const m = /^(?:(\d{4})|-)-(\d{2})-(\d{2})$/.exec(date.trim())
  if (!m) return null
  const year = m[1] ? Number(m[1]) : 0
  const month = Number(m[2])
  const day = Number(m[3])
  if (month < 1 || month > 12 || day < 1 || day > 31) return null
  const start = new Date(today.getFullYear(), today.getMonth(), today.getDate())
  const on = (y: number) => {
    const last = new Date(y, month, 0).getDate()
    return new Date(y, month - 1, Math.min(day, last))
  }
  let next = on(start.getFullYear())
  if (next < start) next = on(start.getFullYear() + 1)
  const days = Math.round((next.getTime() - start.getTime()) / 86_400_000)
  return { month, day, year, next, days, turns: year ? next.getFullYear() - year : 0 }
}

/** addressLines are an address as printed: the street, then code and
 * town (with the region), then the country. */
export function addressLines(a: Address): string[] {
  const street = [a.pobox, a.extended, a.street].filter(Boolean).join(', ')
  const town = [[a.code, a.locality].filter(Boolean).join(' '), a.region].filter(Boolean).join(', ')
  return [street, town, a.country ?? ''].filter(Boolean)
}

/** mapURL opens an address in a map: geo: on the phone (the maps app,
 * which gives directions), OpenStreetMap's search on the desktop. */
export function mapURL(a: Address, mobile: boolean): string {
  const q = encodeURIComponent(addressLines(a).join(', '))
  return mobile ? `geo:0,0?q=${q}` : `https://www.openstreetmap.org/search?query=${q}`
}

/** websiteHref is a URL line as a link: https:// added when it has no scheme. */
export function websiteHref(u: string): string {
  return /^[a-z][a-z0-9+.-]*:/i.test(u) ? u : `https://${u}`
}

/** websiteLabel is a URL without its scheme and trailing slash. */
export function websiteLabel(u: string): string {
  return u.replace(/^https?:\/\//i, '').replace(/\/$/, '')
}

/** vcardName is the file name Share vCard offers: the name, safe for a file. */
export function vcardName(name: string): string {
  return (name.replace(/[\\/:*?"<>|\p{Cc}]+/gu, ' ').replace(/\s+/g, ' ').trim() || 'contact') + '.vcf'
}

/** The pairs the user said are not the same person: kept on this device
 * (decision 0102), as sorted "a|b" ID pairs. */
const notSameKey = 'contacts.not-duplicates'

export function pairKey(a: string, b: string): string {
  return a < b ? `${a}|${b}` : `${b}|${a}`
}

export function notSame(store: Pick<Storage, 'getItem'>): Set<string> {
  try {
    const v = JSON.parse(store.getItem(notSameKey) ?? '[]')
    return new Set(Array.isArray(v) ? v.filter((x) => typeof x === 'string') : [])
  } catch {
    return new Set()
  }
}

export function markNotSame(store: Pick<Storage, 'getItem' | 'setItem'>, a: string, b: string): Set<string> {
  const s = notSame(store)
  s.add(pairKey(a, b))
  store.setItem(notSameKey, JSON.stringify([...s].sort()))
  return s
}

/** splitTags reads the form's tags: comma or space separated, # dropped. */
export function splitTags(s: string): string[] {
  const out: string[] = []
  for (const w of s.split(/[,\s]+/)) {
    const t = w.replace(/^#+/, '').trim()
    if (t && !out.includes(t)) out.push(t)
  }
  return out
}
