// Notes and the item screens (v0.9 phase D, decision 0107): the pure parts
// of the list and the item view, so they can be tested.

import { startOfWeek, type WeekStart } from './dates'

/**
 * parseFilter splits what is typed in a list's filter field: words starting
 * with # name a tag (the last one wins: a list filters by one tag), the
 * rest is text the title or body must hold.
 */
export function parseFilter(s: string): { text: string; tag: string } {
  let tag = ''
  const words: string[] = []
  for (const w of s.trim().split(/\s+/)) {
    if (!w) continue
    if (w.startsWith('#') && w.length > 1) tag = w.slice(1)
    else words.push(w)
  }
  return { text: words.join(' '), tag }
}

/** A group of a list's rows by date: this week, earlier this month, a month
 * of this year, or a year. */
export type DateGroup = { kind: 'week' } | { kind: 'month' } | { kind: 'month-of'; month: number } | { kind: 'year'; year: number }

/** groupOf is the group of a date, seen from now. */
export function groupOf(d: Date, now: Date, weekStart: WeekStart = 'monday'): DateGroup {
  if (d >= startOfWeek(now, weekStart)) return { kind: 'week' }
  if (d.getFullYear() === now.getFullYear() && d.getMonth() === now.getMonth()) return { kind: 'month' }
  if (d.getFullYear() === now.getFullYear()) return { kind: 'month-of', month: d.getMonth() }
  return { kind: 'year', year: d.getFullYear() }
}

const sameGroup = (a: DateGroup, b: DateGroup) => JSON.stringify(a) === JSON.stringify(b)

/**
 * groupRows cuts a list, in its order, into runs of rows of the same date
 * group (by `at`, an RFC 3339 time). Rows stay in their order: a list
 * sorted by title is not grouped (one run, group null).
 */
export function groupRows<T>(rows: T[], at: ((r: T) => string) | null, now: Date, weekStart: WeekStart = 'monday'): { group: DateGroup | null; rows: T[] }[] {
  if (!at) return rows.length ? [{ group: null, rows }] : []
  const out: { group: DateGroup | null; rows: T[] }[] = []
  for (const r of rows) {
    const g = groupOf(new Date(at(r)), now, weekStart)
    const last = out[out.length - 1]
    if (last && last.group && sameGroup(last.group, g)) last.rows.push(r)
    else out.push({ group: g, rows: [r] })
  }
  return out
}

/** shownTags are the first n tags and how many more there are. */
export function shownTags(tags: string[] | null | undefined, n = 3): { shown: string[]; more: number } {
  const all = tags ?? []
  return { shown: all.slice(0, n), more: Math.max(0, all.length - n) }
}

/**
 * wordCount counts the words of an item's Markdown text: code blocks,
 * link targets, images, front matter-like markup and punctuation left out.
 */
export function wordCount(md: string): number {
  const text = md
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/!\[[^\]]*\]\([^)]*\)/g, ' ')
    .replace(/\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/\[\[([^\]|]*\|)?([^\]]*)\]\]/g, '$2')
    .replace(/\{\{<[^>]*>\}\}/g, ' ')
    .replace(/<[^>]+>/g, ' ')
    .replace(/https?:\/\/\S+/g, ' ')
  return (text.match(/[\p{L}\p{N}][\p{L}\p{N}'’_-]*/gu) ?? []).length
}

/** readMinutes is the time to read n words at 230 a minute; 0 for none. */
export const readMinutes = (n: number) => (n > 0 ? Math.max(1, Math.round(n / 230)) : 0)

/** A heading of the outline: its level (2 for ##), id and text. */
export interface Heading {
  level: number
  id: string
  text: string
}

const entities: Record<string, string> = { amp: '&', lt: '<', gt: '>', quot: '"', '#39': "'", apos: "'", nbsp: ' ' }

/**
 * outlineOf lists the headings (h1–h4) of rendered HTML that have an id,
 * in order, their text without tags. The renderer gives each heading an
 * id (h-<slug>).
 */
export function outlineOf(html: string): Heading[] {
  const out: Heading[] = []
  const re = /<h([1-4])\b[^>]*\bid="([^"]+)"[^>]*>([\s\S]*?)<\/h\1>/gi
  for (const m of html.matchAll(re)) {
    const text = m[3]
      .replace(/<[^>]+>/g, '')
      .replace(/&(#?\w+);/g, (all, e: string) => entities[e] ?? (e.startsWith('#') ? String.fromCodePoint(Number(e.slice(1))) : all))
      .trim()
    if (text) out.push({ level: Number(m[1]), id: m[2], text })
  }
  return out
}

/** current is the heading a reader is in: the last one whose top is at
 * or above `line` (px from the top of the text's box); the first when
 * none is yet. tops are the headings' tops, in order. */
export function currentHeading(tops: number[], line: number): number {
  let at = 0
  for (let i = 0; i < tops.length; i++) if (tops[i] <= line) at = i
  return tops.length ? at : -1
}

interface Linked {
  ref: string
  id: string
  kind: string
  title: string
  via: string
}

/** A link of the merged list: both ways, to it, or from it. */
export interface MergedLink<T extends Linked> {
  link: T
  dir: 'both' | 'to' | 'from'
  /** the links field holds it: × takes it away */
  removable: boolean
}

/**
 * mergeLinks puts an item's links (out) and backlinks (back) in one list,
 * an object once with its direction: both ways first, then those it links
 * to, then those linking to it, each by title.
 */
export function mergeLinks<T extends Linked>(out: T[], back: T[], locale?: string): MergedLink<T>[] {
  const by = new Map<string, MergedLink<T>>()
  for (const l of out) {
    const m = by.get(l.ref)
    if (m) m.removable ||= l.via === 'explicit'
    else by.set(l.ref, { link: l, dir: 'to', removable: l.via === 'explicit' })
  }
  for (const l of back) {
    const m = by.get(l.ref)
    if (m) m.dir = 'both'
    else by.set(l.ref, { link: l, dir: 'from', removable: false })
  }
  const rank = { both: 0, to: 1, from: 2 }
  return [...by.values()].sort((a, b) => rank[a.dir] - rank[b.dir] || (a.link.title || a.link.ref).localeCompare(b.link.title || b.link.ref, locale))
}

/** crumbs are a category's levels ("Software / Go" → Software, Go), each
 * with its path to filter by. */
export function crumbs(category: string): { label: string; path: string }[] {
  const parts = category
    .split('/')
    .map((p) => p.trim())
    .filter(Boolean)
  return parts.map((label, i) => ({ label, path: parts.slice(0, i + 1).join(' / ') }))
}
