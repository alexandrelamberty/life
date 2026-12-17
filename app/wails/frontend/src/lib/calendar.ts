// The calendar's views: which days each shows and how it pages.

import { type Key } from './i18n.svelte'
import { addDays, monthGrid, startOfDay, weekDays, type WeekStart } from './dates'

export type View = 'day' | 'week' | 'month' | 'agenda'
/** The desktop's views (the agenda since decision 0103); the phone has no room for seven columns, so it lists the next two weeks instead. */
export const views: View[] = ['day', 'week', 'month', 'agenda']
export const mobileViews: View[] = ['day', 'agenda', 'month']

/** agendaDays is how many days the agenda lists. */
export const agendaDays = 14

/** asView reads a view from the route: week on the desktop, agenda on the phone, unless it names another it has. */
export function asView(s: string | undefined, mobile = false): View {
  const have = mobile ? mobileViews : views
  if (have.includes(s as View)) return s as View
  return mobile ? 'agenda' : 'week'
}

/** days lists the days a view shows around d. */
export function days(view: View, d: Date, ws: WeekStart = 'monday'): Date[] {
  switch (view) {
    case 'day':
      return [startOfDay(d)]
    case 'week':
      return weekDays(d, ws)
    case 'month':
      return monthGrid(d.getFullYear(), d.getMonth(), ws)
    case 'agenda':
      return Array.from({ length: agendaDays }, (_, i) => addDays(startOfDay(d), i))
  }
}

/** range is the days to ask the agenda for: from, up to but not including to. */
export function range(view: View, d: Date, ws: WeekStart = 'monday'): { from: Date; to: Date } {
  const ds = days(view, d, ws)
  return { from: ds[0], to: addDays(ds[ds.length - 1], 1) }
}

/** step moves a view by one page: a day, a week or a month (the 1st, so short months do not skip). */
export function step(view: View, d: Date, dir: 1 | -1): Date {
  switch (view) {
    case 'day':
      return addDays(d, dir)
    case 'week':
      return addDays(d, 7 * dir)
    case 'month':
      return new Date(d.getFullYear(), d.getMonth() + dir, 1)
    case 'agenda':
      return addDays(d, agendaDays * dir)
  }
}

/** title names what a view shows. */
export function title(view: View, d: Date, ws: WeekStart = 'monday', locale?: string): string {
  if (view === 'month') return d.toLocaleDateString(locale, { month: 'long', year: 'numeric' })
  if (view === 'day') return d.toLocaleDateString(locale, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })
  const ds = view === 'agenda' ? days('agenda', d) : weekDays(d, ws)
  const a = ds[0]
  const b = ds[ds.length - 1]
  const sameMonth = a.getMonth() === b.getMonth()
  return `${a.toLocaleDateString(locale, { day: 'numeric', ...(sameMonth ? {} : { month: 'short' }) })} – ${b.toLocaleDateString(locale, {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
  })}`
}

/** slotTime is the time at a fraction of a day, rounded down to 30 minutes, as HH:MM. */
export function slotTime(fraction: number): string {
  const min = Math.min(Math.max(Math.floor((fraction * 24 * 60) / 30) * 30, 0), 23 * 60 + 30)
  return `${String(Math.floor(min / 60)).padStart(2, '0')}:${String(min % 60).padStart(2, '0')}`
}

/**
 * endAfter is the default end of a new event starting at date and time: an
 * hour later, the next day after 23:00. An all-day event (no time) ends the
 * same day.
 */
export function endAfter(date: string, time: string): { date: string; time: string } {
  if (!time) return { date, time: '' }
  const [h, m] = time.split(':').map(Number)
  if (h < 23) return { date, time: `${String(h + 1).padStart(2, '0')}:${String(m).padStart(2, '0')}` }
  const [y, mo, d] = date.split('-').map(Number)
  const next = new Date(y, mo - 1, d + 1)
  const iso = `${next.getFullYear()}-${String(next.getMonth() + 1).padStart(2, '0')}-${String(next.getDate()).padStart(2, '0')}`
  return { date: iso, time: `${String(h - 23).padStart(2, '0')}:${String(m).padStart(2, '0')}` }
}

/** Repetition presets for the event form; anything else is kept as typed. */
export const repeats: [string, Key][] = [
  ['', 'repeat.none'],
  ['FREQ=DAILY', 'repeat.daily'],
  ['FREQ=WEEKLY', 'repeat.weekly'],
  ['FREQ=MONTHLY', 'repeat.monthly'],
  ['FREQ=YEARLY', 'repeat.yearly'],
]

/** The whole day in minutes, the default of app.calendar.hours (decision 0064). */
export const fullDay = { from: 0, to: 24 * 60 }

/**
 * beyond counts the timed events of the local day `day` that lie wholly
 * before `from` or wholly after `to` (minutes from midnight), which a day
 * column showing only those hours does not show. An event that overlaps
 * the hours shown, even by a minute, is not counted: it shows, cut.
 */
export function beyond(day: Date, events: { start: string; end: string }[], from: number, to: number): { before: number; after: number } {
  const y = day.getFullYear()
  const m = day.getMonth()
  const d = day.getDate()
  const dayStart = new Date(y, m, d).getTime()
  const dayEnd = new Date(y, m, d + 1).getTime()
  // Wall-clock times, so a 23- or 25-hour day keeps 06:00 at 06:00.
  const winStart = new Date(y, m, d, 0, from).getTime()
  const winEnd = new Date(y, m, d, 0, to).getTime()
  let before = 0
  let after = 0
  for (const ev of events) {
    const s = Date.parse(ev.start)
    const e = Math.max(Date.parse(ev.end), s)
    if (s >= dayEnd || e < dayStart || (e === dayStart && s < dayStart)) continue // not on this day
    if (e <= winStart && s < winStart) before++
    else if (s >= winEnd) after++
  }
  return { before, after }
}

/**
 * hourHeight is the height of an hour (px) that fits the hours from–to
 * (minutes) in `available` px, at least `min` so that short events stay
 * readable; with too little room the column scrolls instead.
 */
export function hourHeight(available: number, from: number, to: number, min = 28): number {
  const hours = (to - from) / 60
  if (hours <= 0 || available <= 0) return min
  return Math.max(min, Math.floor(available / hours))
}

/**
 * clip cuts an event's box (top and height as fractions of the day) to the
 * hours shown, from–to in minutes, so an event that starts before them
 * shows its title at the top edge rather than above it, out of sight.
 */
export function clip(top: number, height: number, from: number, to: number): { top: number; height: number } {
  const lo = from / (24 * 60)
  const hi = to / (24 * 60)
  const t = Math.max(top, lo)
  const b = Math.min(top + height, hi)
  return { top: t, height: Math.max(b - t, 0) }
}
