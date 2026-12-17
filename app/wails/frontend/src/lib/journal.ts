// The journal screen's rules (v0.9 phase G, decision 0101): stats, entries
// by month, the sections an entry can add, and the activity a day inserts.
// Pure functions, tested in journal.test.ts.
import type { DayRef, JournalDay, JournalSummary } from './api'
import { addDays, isoDate, parseDate } from './dates'
import { daysBetween } from './today'
import { wikiLink } from './wikilink'

/** The moods of an entry, worst to best (X-LIFE-MOOD). */
export const moods = ['rough', 'meh', 'okay', 'good', 'great'] as const
export type Mood = (typeof moods)[number]

/** The sections an entry can add, in order (prompts on blank days). */
export const sections = ['highlights', 'grateful', 'tomorrow', 'lessons', 'people', 'health', 'ideas'] as const
export type Section = (typeof sections)[number]

export interface Stats {
  /** entries dated in today's year */
  year: number
  /** the longest run of days in a row with an entry */
  best: number
  /** days from the last entry on or before today to today; null without one */
  since: number | null
}

/** stats of the journal's entry dates (any order, repeats ignored) on the day today. */
export function stats(dates: string[], today: string): Stats {
  const sorted = [...new Set(dates)].sort()
  const year = sorted.filter((d) => d.slice(0, 4) === today.slice(0, 4)).length
  let best = 0
  let run = 0
  for (let i = 0; i < sorted.length; i++) {
    run = i > 0 && daysBetween(sorted[i - 1], sorted[i]) === 1 ? run + 1 : 1
    best = Math.max(best, run)
  }
  const past = sorted.filter((d) => d <= today)
  const since = past.length ? daysBetween(past[past.length - 1], today) : null
  return { year, best, since }
}

export interface MonthGroup<T> {
  /** YYYY-MM */
  month: string
  entries: T[]
}

/** byMonth groups entries (newest first) by their date's month, keeping their order. */
export function byMonth<T extends { date: string }>(entries: T[]): MonthGroup<T>[] {
  const out: MonthGroup<T>[] = []
  for (const e of entries) {
    const m = e.date.slice(0, 7)
    if (out.at(-1)?.month !== m) out.push({ month: m, entries: [] })
    out.at(-1)!.entries.push(e)
  }
  return out
}

/** hasHeading reports whether the text has a "## heading" line (case ignored). */
export function hasHeading(text: string, heading: string): boolean {
  const want = heading.trim().toLowerCase()
  return text.split('\n').some((l) => /^#{1,6}\s/.test(l.trim()) && l.trim().replace(/^#+\s*/, '').toLowerCase() === want)
}

/** missing lists the sections whose heading (heading(s) names it) the text lacks, in order. */
export function missing(text: string, heading: (s: Section) => string): Section[] {
  return sections.filter((s) => !hasHeading(text, heading(s)))
}

/** A day of "This day" with its lists never null (Go's nil slices). */
export interface Day {
  date: string
  done: DayRef[]
  edited: DayRef[]
  memos: DayRef[]
  events: DayRef[]
  on_this_day: JournalSummary[]
  last: JournalSummary | null
}

/** dayOf fills a JournalDay's missing lists. */
export function dayOf(d: JournalDay): Day {
  return {
    date: d.date,
    done: d.done ?? [],
    edited: d.edited ?? [],
    memos: d.memos ?? [],
    events: d.events ?? [],
    on_this_day: d.on_this_day ?? [],
    last: d.last ?? null,
  }
}

/** The labels of the activity text, translated by the caller. */
export interface ActivityLabels {
  heading: string
  done: string
  edited: string
  memos: string
  events: string
}

/**
 * activity is the Markdown a day's activity inserts: a "## heading"
 * section with one line per kind, each object as a wikilink to its ref (an
 * item's ID, a task's or event's dav: ref) labelled with its title, an
 * event with its time. "" when the day has none.
 */
export function activity(day: Day, labels: ActivityLabels): string {
  const link = (r: DayRef) => {
    const label = r.title.replace(/[[\]|]/g, ' ').replace(/\s+/g, ' ').trim()
    return label ? `[[${r.ref}|${label}]]` : wikiLink(r.ref)
  }
  const refs = (list: DayRef[], timed = false) => list.map((r) => (timed && r.time ? `${link(r)} ${r.time}` : link(r))).join(', ')
  const lines: string[] = []
  if (day.done.length) lines.push(`- ${labels.done}: ${refs(day.done)}`)
  if (day.edited.length) lines.push(`- ${labels.edited}: ${refs(day.edited)}`)
  if (day.memos.length) lines.push(`- ${labels.memos}: ${refs(day.memos)}`)
  if (day.events.length) lines.push(`- ${labels.events}: ${refs(day.events, true)}`)
  return lines.length ? `## ${labels.heading}\n${lines.join('\n')}` : ''
}

/**
 * appendSection adds a section at the end of an entry's text, after a blank
 * line; the cursor goes at its end.
 */
export function appendSection(text: string, section: string): { text: string; cursor: number } {
  const body = text.replace(/\s+$/, '')
  const out = body ? `${body}\n\n${section}\n` : `${section}\n`
  return { text: out, cursor: out.length }
}

/** shiftDay is the day n days from day (YYYY-MM-DD). */
export function shiftDay(day: string, n: number): string {
  return isoDate(addDays(parseDate(day), n))
}
