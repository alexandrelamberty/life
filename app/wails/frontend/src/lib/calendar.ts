// The calendar's views: which days each shows and how it pages.

import { addDays, monthGrid, startOfDay, weekDays, type WeekStart } from './dates'

export type View = 'day' | 'week' | 'month' | 'agenda'
/** The desktop's views; the phone has no room for seven columns, so it lists the next two weeks instead. */
export const views: View[] = ['day', 'week', 'month']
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
export const repeats: [string, string][] = [
  ['', 'Does not repeat'],
  ['FREQ=DAILY', 'Every day'],
  ['FREQ=WEEKLY', 'Every week'],
  ['FREQ=MONTHLY', 'Every month'],
  ['FREQ=YEARLY', 'Every year'],
]
