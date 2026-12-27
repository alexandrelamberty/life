import { locale as appLocale, t } from './i18n.svelte'
// Date helpers. Dates cross to Go as YYYY-MM-DD in the local zone; times
// come back as RFC 3339 strings in the local zone.

export type WeekStart = 'monday' | 'tuesday' | 'wednesday' | 'thursday' | 'friday' | 'saturday' | 'sunday'

const weekdays: WeekStart[] = ['sunday', 'monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday']

const pad = (n: number) => String(n).padStart(2, '0')

/** isoDate formats a local date as YYYY-MM-DD. */
export function isoDate(d: Date): string {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

/** parseDate reads YYYY-MM-DD as local midnight. */
export function parseDate(s: string): Date {
  const [y, m, d] = s.split('-').map(Number)
  return new Date(y, m - 1, d)
}

/** dayShort writes a YYYY-MM-DD day short: "Jan 5", with the year when it is not this one. */
export function dayShort(s: string, now = new Date(), locale = appLocale()): string {
  const d = parseDate(s)
  if (isNaN(d.getTime())) return s
  const opts: Intl.DateTimeFormatOptions = { month: 'short', day: 'numeric' }
  if (d.getFullYear() !== now.getFullYear()) opts.year = 'numeric'
  return d.toLocaleDateString(locale, opts)
}

/** addDays moves by calendar days (keeps the wall-clock time across DST). */
export function addDays(d: Date, n: number): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate() + n, d.getHours(), d.getMinutes())
}

export function startOfDay(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate())
}

export function sameDay(a: Date, b: Date): boolean {
  return a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate()
}

/** startOfWeek is the first day of the week containing d. */
export function startOfWeek(d: Date, start: WeekStart = 'monday'): Date {
  const first = weekdays.indexOf(start)
  const back = (d.getDay() - first + 7) % 7
  return startOfDay(addDays(d, -back))
}

/** weekDays lists the 7 days of the week containing d. */
export function weekDays(d: Date, start: WeekStart = 'monday'): Date[] {
  const s = startOfWeek(d, start)
  return Array.from({ length: 7 }, (_, i) => addDays(s, i))
}

/**
 * monthGrid lists the days shown for a month: whole weeks from the week of
 * the 1st to the week of the last day (4 to 6 weeks).
 */
export function monthGrid(year: number, month: number, start: WeekStart = 'monday'): Date[] {
  const first = new Date(year, month, 1)
  const last = new Date(year, month + 1, 0)
  const out: Date[] = []
  for (let d = startOfWeek(first, start); d <= last || out.length % 7 !== 0; d = addDays(d, 1)) {
    out.push(d)
  }
  return out
}

/** weekdayNames are short names in week order, e.g. Mon … Sun. */
export function weekdayNames(start: WeekStart = 'monday', locale = appLocale()): string[] {
  return weekDays(new Date(2026, 0, 5), start).map((d) => d.toLocaleDateString(locale, { weekday: 'short' }))
}

/** timeOf shows the local time of an RFC 3339 string, e.g. 14:05. */
export function timeOf(rfc3339: string): string {
  const d = new Date(rfc3339)
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`
}

/** dayLabel names a day relative to today: Today, Tomorrow, Yesterday, or the date. */
export function dayLabel(d: Date, today: Date, locale = appLocale()): string {
  const diff = Math.round((startOfDay(d).getTime() - startOfDay(today).getTime()) / 86400000)
  if (diff === 0) return t('dates.today')
  if (diff === 1) return t('dates.tomorrow')
  if (diff === -1) return t('dates.yesterday')
  return d.toLocaleDateString(locale, { weekday: 'short', day: 'numeric', month: 'short' })
}
