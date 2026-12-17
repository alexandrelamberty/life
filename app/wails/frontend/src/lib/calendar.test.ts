import { describe, expect, it } from 'vitest'
import { asView, beyond, clip, days, endAfter, hourHeight, range, slotTime, step, title } from './calendar'
import { isoDate } from './dates'

const d = new Date(2026, 11, 9) // Wednesday 2026-12-09

describe('calendar views', () => {
  it('reads a view from the route', () => {
    expect(asView('month')).toBe('month')
    expect(asView(undefined)).toBe('week')
    expect(asView('year')).toBe('week')
    expect(asView('agenda')).toBe('agenda')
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

describe('beyond', () => {
  const day = new Date(2026, 11, 7)
  const at = (d: number, h: number, m = 0) => new Date(2026, 11, d, h, m).toISOString()
  const ev = (s: string, e: string) => ({ start: s, end: e })
  const from = 6 * 60
  const to = 22 * 60
  const cases: [string, { start: string; end: string }[], { before: number; after: number }][] = [
    ['inside', [ev(at(7, 9), at(7, 10))], { before: 0, after: 0 }],
    ['early', [ev(at(7, 4), at(7, 5))], { before: 1, after: 0 }],
    ['ends as the hours start', [ev(at(7, 5), at(7, 6))], { before: 1, after: 0 }],
    ['overlaps the start: shown, cut', [ev(at(7, 5), at(7, 7))], { before: 0, after: 0 }],
    ['late', [ev(at(7, 22), at(7, 23))], { before: 0, after: 1 }],
    ['overlaps the end: shown, cut', [ev(at(7, 21), at(7, 23))], { before: 0, after: 0 }],
    ['from the night before', [ev(at(6, 23), at(7, 2))], { before: 1, after: 0 }],
    ['into the next night', [ev(at(7, 23), at(8, 2))], { before: 0, after: 1 }],
    ['ends at midnight before the day: not on it', [ev(at(6, 22), at(7, 0))], { before: 0, after: 0 }],
    ['another day', [ev(at(8, 4), at(8, 5))], { before: 0, after: 0 }],
    ['several', [ev(at(7, 1), at(7, 2)), ev(at(7, 3), at(7, 4)), ev(at(7, 23), at(7, 23, 30))], { before: 2, after: 1 }],
  ]
  for (const [name, events, want] of cases) it(name, () => expect(beyond(day, events, from, to)).toEqual(want))
  it('a 23-hour day keeps 06:00 at 06:00 (Brussels, 29 March 2026)', () => {
    const dst = new Date(2026, 2, 29)
    const t = (h: number, m = 0) => new Date(2026, 2, 29, h, m).toISOString()
    expect(beyond(dst, [ev(t(5), t(5, 59)), ev(t(6), t(7)), ev(t(22), t(23))], from, to)).toEqual({ before: 1, after: 1 })
  })
  it('the whole day hides nothing', () => expect(beyond(day, [ev(at(7, 0), at(7, 1)), ev(at(7, 23), at(7, 23, 59))], 0, 1440)).toEqual({ before: 0, after: 0 }))
})

describe('hourHeight', () => {
  const cases: [number, number, number, number][] = [
    [800, 360, 1320, 50], // 16 hours in 800 px
    [600, 360, 1320, 37],
    [300, 360, 1320, 28], // too little room: the minimum, and the column scrolls
    [1200, 0, 1440, 50],
    [0, 360, 1320, 28],
  ]
  for (const [avail, from, to, want] of cases) it(`${avail}px for ${from}-${to}`, () => expect(hourHeight(avail, from, to)).toBe(want))
})

describe('clip', () => {
  const h = 1 / 24 // an hour, as a fraction of the day
  const cases: [string, number, number, { top: number; height: number }][] = [
    ['inside: unchanged', 9 * h, h, { top: 9 * h, height: h }],
    ['starts before: from the top edge', 5 * h, 2 * h, { top: 6 * h, height: h }],
    ['ends after: to the bottom edge', 21 * h, 2 * h, { top: 21 * h, height: h }],
    ['wholly outside: no height', 2 * h, h, { top: 6 * h, height: 0 }],
  ]
  for (const [name, top, height, want] of cases)
    it(name, () => {
      const got = clip(top, height, 360, 1320)
      expect(got.top).toBeCloseTo(want.top)
      expect(got.height).toBeCloseTo(want.height)
    })
  it('the whole day changes nothing', () => {
    const got = clip(5 * h, 2 * h, 0, 1440)
    expect(got.top).toBeCloseTo(5 * h)
    expect(got.height).toBeCloseTo(2 * h)
  })
})
