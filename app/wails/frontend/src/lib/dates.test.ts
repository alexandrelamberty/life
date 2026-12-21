import { describe, expect, it } from 'vitest'
import { addDays, dayLabel, dayShort, isoDate, monthGrid, parseDate, startOfWeek, timeOf, weekDays } from './dates'

describe('dates', () => {
  it('formats and parses local dates', () => {
    expect(isoDate(new Date(2026, 11, 7, 23, 59))).toBe('2026-12-07')
    expect(parseDate('2026-03-29').getHours()).toBe(0)
    expect(isoDate(parseDate('2026-02-28'))).toBe('2026-02-28')
  })

  it.each([
    ['monday', '2026-12-09', '2026-12-07'],
    ['monday', '2026-12-07', '2026-12-07'],
    ['monday', '2026-12-13', '2026-12-07'],
    ['sunday', '2026-12-09', '2026-12-06'],
    ['sunday', '2026-12-06', '2026-12-06'],
    ['saturday', '2026-12-11', '2026-12-05'],
  ] as const)('week starting %s: %s is in the week of %s', (start, day, want) => {
    expect(isoDate(startOfWeek(parseDate(day), start))).toBe(want)
  })

  it('lists a week across the DST change, one entry per day', () => {
    const days = weekDays(parseDate('2026-03-25'), 'monday').map(isoDate)
    expect(days).toEqual(['2026-03-23', '2026-03-24', '2026-03-25', '2026-03-26', '2026-03-27', '2026-03-28', '2026-03-29'])
    expect(isoDate(addDays(parseDate('2026-03-29'), 1))).toBe('2026-03-30')
  })

  it.each([
    [2026, 11, 'monday', '2026-11-30', '2027-01-03', 35], // December 2026
    [2026, 1, 'monday', '2026-01-26', '2026-03-01', 35],
    [2027, 1, 'monday', '2027-02-01', '2027-02-28', 28], // February 2027: exactly 4 weeks
    [2026, 7, 'monday', '2026-07-27', '2026-09-06', 42], // August 2026: 6 weeks
    [2026, 11, 'sunday', '2026-11-29', '2027-01-02', 35],
  ] as const)('month grid %i-%i (%s)', (y, m, start, first, last, n) => {
    const g = monthGrid(y, m, start)
    expect(g.length).toBe(n)
    expect(isoDate(g[0])).toBe(first)
    expect(isoDate(g[g.length - 1])).toBe(last)
  })

  it('shows local times and relative days', () => {
    expect(timeOf('2026-12-08T10:05:00+01:00')).toBe('10:05')
    expect(timeOf('2026-12-08T09:05:00Z')).toBe('10:05')
    const today = parseDate('2026-12-07')
    expect(dayLabel(parseDate('2026-12-07'), today)).toBe('Today')
    expect(dayLabel(parseDate('2026-12-08'), today)).toBe('Tomorrow')
    expect(dayLabel(parseDate('2026-12-06'), today)).toBe('Yesterday')
  })
})

describe('dayShort', () => {
  const now = new Date(2026, 11, 21)
  it('leaves out this year', () => expect(dayShort('2026-12-24', now, 'en')).toBe('Dec 24'))
  it('writes another year', () => expect(dayShort('2027-01-05', now, 'en')).toBe('Jan 5, 2027'))
  it('keeps what is no date', () => expect(dayShort('soon', now, 'en')).toBe('soon'))
})
