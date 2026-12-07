import { describe, expect, it } from 'vitest'
import { asView, days, endAfter, range, slotTime, step, title } from './calendar'
import { isoDate } from './dates'

const d = new Date(2026, 11, 9) // Wednesday 2026-12-09

describe('calendar views', () => {
  it('reads a view from the route', () => {
    expect(asView('month')).toBe('month')
    expect(asView(undefined)).toBe('week')
    expect(asView('year')).toBe('week')
    expect(asView('agenda')).toBe('week')
  })
  it('reads a view on the phone', () => {
    expect(asView(undefined, true)).toBe('agenda')
    expect(asView('week', true)).toBe('agenda')
    expect(asView('month', true)).toBe('month')
    expect(asView('day', true)).toBe('day')
  })
  it.each([
    ['day', 'monday', '2026-12-09', '2026-12-10', 1],
    ['week', 'monday', '2026-12-07', '2026-12-14', 7],
    ['week', 'sunday', '2026-12-06', '2026-12-13', 7],
    ['month', 'monday', '2026-11-30', '2027-01-04', 35],
    ['agenda', 'monday', '2026-12-09', '2026-12-23', 14],
  ] as const)('%s from %s', (view, ws, from, to, n) => {
    const r = range(view, d, ws)
    expect([isoDate(r.from), isoDate(r.to)]).toEqual([from, to])
    expect(days(view, d, ws)).toHaveLength(n)
  })
  it.each([
    ['day', 1, '2026-12-10'],
    ['day', -1, '2026-12-08'],
    ['week', 1, '2026-12-16'],
    ['month', 1, '2027-01-01'],
    ['month', -1, '2026-11-01'],
    ['agenda', 1, '2026-12-23'],
    ['agenda', -1, '2026-11-25'],
  ] as const)('steps %s by %d', (view, dir, want) => {
    expect(isoDate(step(view, d, dir))).toBe(want)
  })
  it('does not skip short months', () => {
    expect(isoDate(step('month', new Date(2027, 0, 31), 1))).toBe('2027-02-01')
  })
  it.each([
    [0, '00:00'],
    [0.5, '12:00'],
    [10.75 / 24, '10:30'],
    [0.9999, '23:30'],
    [-0.1, '00:00'],
  ])('slot at %f is %s', (f, want) => {
    expect(slotTime(f)).toBe(want)
  })
})

describe('endAfter', () => {
  it.each([
    ['2026-12-09', '10:30', '2026-12-09', '11:30'],
    ['2026-12-31', '23:15', '2027-01-01', '00:15'],
    ['2026-12-09', '', '2026-12-09', ''],
  ])('%s %s', (date, time, wd, wt) => {
    expect(endAfter(date, time)).toEqual({ date: wd, time: wt })
  })
})

describe('agenda title', () => {
  it('names the first and last day', () => {
    expect(title('agenda', d, 'monday', 'en-GB')).toBe('9 – 22 Dec 2026')
    expect(title('agenda', new Date(2026, 11, 25), 'monday', 'en-GB')).toBe('25 Dec – 7 Jan 2027')
  })
})
