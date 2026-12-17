// The redesigned calendar (decision 0103): the week number, the mini
// month's busy days, the all-day lane's bars, dragging on empty time, the
// Upcoming list, the To schedule list and the calendars' counts. Pure.

import { addDays, isoDate, parseDate, startOfDay } from './dates'

/** isoWeek is the ISO 8601 week number of a date (weeks start on Monday). */
export function isoWeek(d: Date): number {
  const t = new Date(Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()))
  const day = t.getUTCDay() || 7
  t.setUTCDate(t.getUTCDate() + 4 - day) // the week's Thursday
  const jan1 = new Date(Date.UTC(t.getUTCFullYear(), 0, 1))
  return Math.ceil(((t.getTime() - jan1.getTime()) / 86400000 + 1) / 7)
}

interface Span {
  start: string // RFC 3339
  end: string // exclusive
  all_day: boolean
}

/** daysOf lists the local days (YYYY-MM-DD) an occurrence touches: an
 *  all-day one up to the day before its end, a timed one up to the day of
 *  its end (not the next midnight). */
export function daysOf(o: Span): string[] {
  const s = startOfDay(new Date(o.start))
  let e = new Date(o.end)
  if (o.all_day || (e.getHours() === 0 && e.getMinutes() === 0 && e > s)) e = addDays(startOfDay(e), -1)
  e = startOfDay(e)
  const out: string[] = []
  for (let d = s; d <= e && out.length < 400; d = addDays(d, 1)) out.push(isoDate(d))
  return out.length ? out : [isoDate(s)]
}

/** busyDays are the days with something on them, for the mini month's dots. */
export function busyDays(occ: Span[]): Set<string> {
  const out = new Set<string>()
  for (const o of occ) for (const d of daysOf(o)) out.add(d)
  return out
}

/** A bar of the all-day lane: from a column, over span columns, on a row. */
export interface Bar<T> {
  item: T
  col: number
  span: number
  row: number
  /** it starts before the first day shown, or ends after the last */
  cutStart: boolean
  cutEnd: boolean
}

/**
 * laneBars places all-day items on the days shown (each a local midnight):
 * one bar per item, as many columns as the days it covers, on the first
 * row free over them. Items are taken longest first, then by start, so
 * long ones lie on top as calendars draw them.
 */
export function laneBars<T extends { first: string; last: string }>(days: Date[], items: T[]): Bar<T>[] {
  const keys = days.map(isoDate)
  const first = keys[0]
  const last = keys[keys.length - 1]
  const len = (x: T) => daysBetween(x.first, x.last)
  const sorted = items.filter((x) => x.last >= first && x.first <= last).sort((a, b) => len(b) - len(a) || a.first.localeCompare(b.first))
  const rows: boolean[][] = []
  const out: Bar<T>[] = []
  for (const item of sorted) {
    const a = Math.max(0, keys.indexOf(item.first < first ? first : item.first))
    const b = keys.indexOf(item.last > last ? last : item.last)
    let row = 0
    while (rows[row]?.slice(a, b + 1).some(Boolean)) row++
    rows[row] ??= keys.map(() => false)
    for (let i = a; i <= b; i++) rows[row][i] = true
    out.push({ item, col: a, span: b - a + 1, row, cutStart: item.first < first, cutEnd: item.last > last })
  }
  return out
}

/** daysBetween counts the days from a to b (YYYY-MM-DD). */
function daysBetween(a: string, b: string): number {
  return Math.round((parseDate(b).getTime() - parseDate(a).getTime()) / 86400000)
}

/** snap rounds minutes from midnight to a step (15 minutes), within the day. */
export function snap(min: number, step = 15): number {
  return Math.min(24 * 60, Math.max(0, Math.round(min / step) * step))
}

/** dragSpan is the time a drag on empty time covers, from where it began to
 *  where it is, in either direction, snapped, at least one step long. */
export function dragSpan(a: number, b: number, step = 15): { from: number; to: number } {
  let from = snap(Math.min(a, b), step)
  let to = snap(Math.max(a, b), step)
  if (to - from < step) to = from + step
  if (to > 24 * 60) (to = 24 * 60), (from = to - step)
  return { from, to }
}

/** hhmm writes minutes from midnight as HH:MM. */
export const hhmm = (min: number) => `${String(Math.floor(min / 60)).padStart(2, '0')}:${String(min % 60).padStart(2, '0')}`

/** upcoming lists the next n occurrences that have not ended by now, by start. */
export function upcoming<T extends { id: string; start: string; end: string }>(occ: T[], now: Date, n = 5): T[] {
  return occ
    .filter((o) => new Date(o.end) > now || (o.end === o.start && new Date(o.start) >= now))
    .sort((a, b) => a.start.localeCompare(b.start))
    .slice(0, n)
}

interface Open {
  id: string
  done: boolean
  overdue: boolean
  priority: number
  due: { date: string }
}

/**
 * toSchedule lists open tasks to drag onto the week: those not already
 * blocked, late first, then by due date (none last), then priority
 * (undefined last), at most n.
 */
export function toSchedule<T extends Open>(tasks: T[], blocked: Set<string>, n = 8): T[] {
  const pri = (p: number) => (p > 0 ? p : 10)
  return tasks
    .filter((t) => !t.done && !blocked.has(t.id))
    .sort(
      (a, b) =>
        Number(b.overdue) - Number(a.overdue) ||
        (a.due.date || '9999').localeCompare(b.due.date || '9999') ||
        pri(a.priority) - pri(b.priority),
    )
    .slice(0, n)
}

/** countBy counts occurrences per calendar, an event once however often it repeats. */
export function countBy(occ: { id: string; calendar: string }[]): Record<string, number> {
  const seen = new Set<string>()
  const out: Record<string, number> = {}
  for (const o of occ) {
    if (seen.has(o.id)) continue
    seen.add(o.id)
    out[o.calendar] = (out[o.calendar] ?? 0) + 1
  }
  return out
}

/** Where the device keeps the calendars it hides, and whether task due dates show. */
export const hiddenKey = 'life.calendar.hidden'
export const dueLayerKey = 'life.calendar.due'

/** readHidden reads the hidden calendars' slugs; anything unreadable is none. */
export function readHidden(s: string | null): string[] {
  try {
    const v = JSON.parse(s ?? '[]')
    return Array.isArray(v) ? v.filter((x) => typeof x === 'string') : []
  } catch {
    return []
  }
}

/** blockEnd is the time a block or new event dropped at start ends: an hour
 *  later, cut at midnight. */
export const blockEnd = (start: number, length = 60) => Math.min(24 * 60, start + length)
