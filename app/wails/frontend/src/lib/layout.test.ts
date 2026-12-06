import { describe, expect, it } from 'vitest'
import { allDayOn, layoutDay, minHeight } from './layout'
import { parseDate } from './dates'

const ev = (id: string, start: string, end: string) => ({ id, start, end })
const day = parseDate('2026-12-08')
const at = (hm: string) => `2026-12-08T${hm}:00+01:00`

describe('layoutDay', () => {
  it('places one event by time', () => {
    const [p] = layoutDay(day, [ev('a', at('06:00'), at('12:00'))])
    expect(p.top).toBeCloseTo(0.25)
    expect(p.height).toBeCloseTo(0.25)
    expect([p.column, p.columns]).toEqual([0, 1])
  })

  it('splits overlapping events into columns and keeps others full width', () => {
    const ps = layoutDay(day, [
      ev('a', at('09:00'), at('10:00')),
      ev('b', at('09:30'), at('11:00')),
      ev('c', at('10:00'), at('10:30')), // a has ended: c takes column 0
      ev('d', at('14:00'), at('15:00')),
    ])
    const by = Object.fromEntries(ps.map((p) => [p.event.id, [p.column, p.columns]]))
    expect(by).toEqual({ a: [0, 2], b: [1, 2], c: [0, 2], d: [0, 1] })
  })

  it('needs a third column when three events overlap at once', () => {
    const ps = layoutDay(day, [ev('a', at('09:00'), at('12:00')), ev('b', at('10:00'), at('12:00')), ev('c', at('11:00'), at('12:00'))])
    expect(ps.map((p) => [p.column, p.columns])).toEqual([[0, 3], [1, 3], [2, 3]])
  })

  it('clips events that cross midnight and marks them', () => {
    const ps = layoutDay(day, [
      ev('late', '2026-12-07T22:00:00+01:00', at('02:00')),
      ev('night', at('23:00'), '2026-12-09T01:00:00+01:00'),
    ])
    const late = ps.find((p) => p.event.id === 'late')!
    expect(late.top).toBe(0)
    expect(late.height).toBeCloseTo(2 / 24)
    expect([late.startsBefore, late.endsAfter]).toEqual([true, false])
    const night = ps.find((p) => p.event.id === 'night')!
    expect(night.top + night.height).toBeCloseTo(1)
    expect(night.endsAfter).toBe(true)
  })

  it('leaves out events of other days, keeps zero-length ones visible', () => {
    const ps = layoutDay(day, [
      ev('yesterday', '2026-12-07T10:00:00+01:00', '2026-12-07T11:00:00+01:00'),
      ev('ends at midnight', '2026-12-07T23:00:00+01:00', at('00:00')),
      ev('reminder', at('08:00'), at('08:00')),
    ])
    expect(ps.map((p) => p.event.id)).toEqual(['reminder'])
    expect(ps[0].height).toBeCloseTo(minHeight)
  })

  it('lays out a 23-hour DST day by real time', () => {
    const dst = parseDate('2026-03-29') // Europe/Brussels: 02:00 → 03:00
    const [p] = layoutDay(dst, [ev('noon', '2026-03-29T12:00:00+02:00', '2026-03-29T13:00:00+02:00')])
    expect(p.top).toBeCloseTo(11 / 23) // 11 real hours after midnight
    expect(p.height).toBeCloseTo(1 / 23)
  })

  it('lays out a 25-hour DST day by real time', () => {
    const dst = parseDate('2026-10-25') // 03:00 → 02:00
    const [p] = layoutDay(dst, [ev('noon', '2026-10-25T12:00:00+01:00', '2026-10-25T13:00:00+01:00')])
    expect(p.top).toBeCloseTo(13 / 25)
  })
})

describe('allDayOn', () => {
  it('covers each day of a multi-day event, end exclusive', () => {
    const s = '2026-12-07T00:00:00+01:00', e = '2026-12-09T00:00:00+01:00'
    expect(allDayOn(parseDate('2026-12-06'), s, e)).toBe(false)
    expect(allDayOn(parseDate('2026-12-07'), s, e)).toBe(true)
    expect(allDayOn(parseDate('2026-12-08'), s, e)).toBe(true)
    expect(allDayOn(parseDate('2026-12-09'), s, e)).toBe(false)
  })
})
