// Today (v0.9 redesign, phase C): the pure parts of the screen, so they can
// be tested: the task tabs, ages, the day's timeline, the journal's week
// strip, the shopping lists merged, the quick capture's types.

import { addDays, isoDate, parseDate } from './dates'

/** The tabs of Today's tasks. */
export const taskTabs = ['overdue', 'today', 'upcoming'] as const
export type TaskTab = (typeof taskTabs)[number]

/** How many days ahead Upcoming looks, today left out. */
export const upcomingDays = 7

interface Due {
  done?: boolean
  overdue: boolean
  due: { date: string; time?: string }
}

/**
 * splitTasks sorts open tasks into Today's tabs: overdue (oldest first),
 * due today (not yet late), and due in the next upcomingDays days (soonest
 * first). Tasks without a due date, or due later, are in none.
 */
export function splitTasks<T extends Due>(tasks: T[], today: string, ahead = upcomingDays): Record<TaskTab, T[]> {
  const last = isoDate(addDays(parseDate(today), ahead))
  const key = (t: T) => t.due.date + ' ' + (t.due.time || '99:99')
  const out: Record<TaskTab, T[]> = { overdue: [], today: [], upcoming: [] }
  for (const t of tasks) {
    if (t.done || !t.due.date) continue
    if (t.overdue) out.overdue.push(t)
    else if (t.due.date === today) out.today.push(t)
    else if (t.due.date > today && t.due.date <= last) out.upcoming.push(t)
  }
  for (const k of taskTabs) out[k].sort((a, b) => (key(a) < key(b) ? -1 : key(a) > key(b) ? 1 : 0))
  return out
}

/** firstTab is the tab to open: the first with tasks, else Today. */
export function firstTab(split: Record<TaskTab, unknown[]>): TaskTab {
  return taskTabs.find((k) => split[k].length > 0) ?? 'today'
}

/** daysBetween counts whole calendar days from a to b (YYYY-MM-DD). */
export function daysBetween(a: string, b: string): number {
  return Math.round((parseDate(b).getTime() - parseDate(a).getTime()) / 86_400_000)
}

/** An age: how long ago, in the largest unit that fits. */
export interface Age {
  n: number
  unit: 'd' | 'w' | 'mo' | 'y'
}

/**
 * ageOf is how long before today a date is, for an overdue task: days up
 * to two weeks, then weeks up to two months, then months, then years.
 * null for today or a later date.
 */
export function ageOf(date: string, today: string): Age | null {
  const d = daysBetween(date, today)
  if (d <= 0) return null
  if (d < 14) return { n: d, unit: 'd' }
  if (d < 60) return { n: Math.floor(d / 7), unit: 'w' }
  if (d < 730) return { n: Math.floor(d / 30), unit: 'mo' }
  return { n: Math.floor(d / 365), unit: 'y' }
}

interface Timed {
  start: string
  end: string
  all_day: boolean
}

/** A timed event placed on the day's timeline: top and height in % of it. */
export interface Placed<T> {
  ev: T
  top: number
  height: number
}

/**
 * place puts the day's timed events on a timeline that shows the hours
 * from–to (minutes from midnight) of the local day `day`: each is cut to
 * the window, and one wholly outside it is left out. All-day events are
 * left out too (they go above the timeline).
 */
export function place<T extends Timed>(events: T[], day: Date, from: number, to: number): Placed<T>[] {
  const y = day.getFullYear()
  const m = day.getMonth()
  const d = day.getDate()
  const winStart = new Date(y, m, d, 0, from).getTime()
  const winEnd = new Date(y, m, d, 0, to).getTime()
  const span = winEnd - winStart
  const out: Placed<T>[] = []
  if (span <= 0) return out
  for (const ev of events) {
    if (ev.all_day) continue
    const s = Date.parse(ev.start)
    const e = Math.max(Date.parse(ev.end), s)
    // Outside: starts at or after the end, or ends before the start (an
    // event ending right at the start shows nothing of itself).
    if (s >= winEnd || e < winStart || (e === winStart && s < e)) continue
    const a = Math.max(s, winStart)
    const b = Math.min(e, winEnd)
    out.push({ ev, top: ((a - winStart) / span) * 100, height: ((b - a) / span) * 100 })
  }
  return out
}

/** nowAt is where `now` lies on that timeline, in %; null outside it. */
export function nowAt(now: Date, from: number, to: number): number | null {
  const min = now.getHours() * 60 + now.getMinutes()
  if (min < from || min > to || to <= from) return null
  return ((min - from) / (to - from)) * 100
}

/**
 * hourMarks are the hours a timeline from–to labels: every `step` hours
 * from the first whole hour, as minutes from midnight.
 */
export function hourMarks(from: number, to: number, step = 2): number[] {
  const out: number[] = []
  for (let h = Math.ceil(from / 60) * 60; h <= to; h += step * 60) out.push(h)
  return out
}

/** The timeline's hours when app.calendar.hours shows the whole day. */
export const defaultHours = { from: 8 * 60, to: 22 * 60 }

/** One day of the journal's week strip. */
export interface StripDay {
  date: string
  has: boolean
  today: boolean
}

/** weekStrip is the `n` days ending today, oldest first, each with whether
 * it has a journal entry. */
export function weekStrip(dates: Iterable<string>, today: string, n = 7): StripDay[] {
  const has = new Set(dates)
  const t = parseDate(today)
  const out: StripDay[] = []
  for (let i = n - 1; i >= 0; i--) {
    const date = isoDate(addDays(t, -i))
    out.push({ date, has: has.has(date), today: i === 0 })
  }
  return out
}

/** The journal's prompts: each adds a heading to the entry. */
export const prompts = ['highlights', 'grateful', 'tomorrow'] as const
export type Prompt = (typeof prompts)[number]

/**
 * withHeading adds "## heading" at the end of an entry's text (after a
 * blank line), unless the text already has that heading; the cursor goes
 * after it.
 */
export function withHeading(text: string, heading: string): { text: string; cursor: number } {
  const line = `## ${heading}`
  const at = text.split('\n').findIndex((l) => l.trim() === line)
  if (at >= 0) {
    const cursor = text.split('\n').slice(0, at + 1).join('\n').length
    return { text, cursor }
  }
  const head = text.replace(/\s+$/, '')
  const next = (head ? head + '\n\n' : '') + line + '\n\n'
  return { text: next, cursor: next.length }
}

/** An entry of the shopping lists merged: the same thing on several lists,
 * or twice on one, is one row with a count. */
export interface Buy {
  key: string
  summary: string
  ids: string[]
  lists: string[]
}

/** keyOf is what two entries share when they are the same thing. */
export const keyOf = (s: string) => s.trim().replace(/\s+/g, ' ').toLocaleLowerCase()

/** mergeBuys merges open shopping entries by keyOf, in alphabetical order. */
export function mergeBuys(tasks: { id: string; summary: string; list: string }[], locale?: string): Buy[] {
  const by = new Map<string, Buy>()
  for (const t of tasks) {
    const key = keyOf(t.summary)
    if (!key) continue
    const b = by.get(key)
    if (b) {
      b.ids.push(t.id)
      if (!b.lists.includes(t.list)) b.lists.push(t.list)
    } else by.set(key, { key, summary: t.summary.trim(), ids: [t.id], lists: [t.list] })
  }
  return [...by.values()].sort((a, b) => a.summary.localeCompare(b.summary, locale, { sensitivity: 'base' }))
}

/** boughtSince counts the entries completed at or after `since`. */
export function boughtSince(tasks: { done: boolean; completed?: string }[], since: Date): number {
  const t = since.getTime()
  return tasks.filter((x) => x.done && x.completed && Date.parse(x.completed) >= t).length
}

/** The types the quick capture makes, in the order Tab goes through. */
export const captureTypes = ['memo', 'task', 'idea', 'note'] as const
export type CaptureType = (typeof captureTypes)[number]

/** nextType is the capture type after (or with back, before) `t`. */
export function nextType(t: CaptureType, back = false): CaptureType {
  const i = captureTypes.indexOf(t)
  const n = captureTypes.length
  return captureTypes[(i + (back ? n - 1 : 1)) % n]
}

/**
 * onDay reports whether an occurrence touches the local day `day`: its
 * start is before the day's end and its (exclusive) end after the day's
 * start; an event without length counts on the day it is at.
 */
export function onDay(o: { start: string; end: string }, day: Date): boolean {
  const from = new Date(day.getFullYear(), day.getMonth(), day.getDate()).getTime()
  const to = new Date(day.getFullYear(), day.getMonth(), day.getDate() + 1).getTime()
  const s = Date.parse(o.start)
  const e = Date.parse(o.end)
  if (e <= s) return s >= from && s < to
  return s < to && e > from
}
