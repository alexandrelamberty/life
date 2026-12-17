import { describe, expect, it } from 'vitest'
import { blockEnd, busyDays, countBy, daysOf, dragSpan, hhmm, isoWeek, laneBars, readHidden, snap, toSchedule, upcoming } from './calweek'
import { parseDate, weekDays } from './dates'

describe('isoWeek', () => {
  const cases: [string, number][] = [
    ['2026-12-15', 51],
    ['2026-12-31', 53],
    ['2027-01-01', 53],
    ['2027-01-04', 1],
    ['2026-01-01', 1],
    ['2025-12-29', 1],
  ]
  for (const [d, w] of cases) it(d, () => expect(isoWeek(parseDate(d))).toBe(w))
})

const at = (s: string) => new Date(s).toISOString()

describe('daysOf', () => {
  it('a timed event on one day', () => expect(daysOf({ start: at('2026-12-15T10:00'), end: at('2026-12-15T11:00'), all_day: false })).toEqual(['2026-12-15']))
  it('a timed event ending at midnight', () => expect(daysOf({ start: at('2026-12-15T22:00'), end: at('2026-12-16T00:00'), all_day: false })).toEqual(['2026-12-15']))
  it('a timed event over midnight', () => expect(daysOf({ start: at('2026-12-15T22:00'), end: at('2026-12-16T02:00'), all_day: false })).toEqual(['2026-12-15', '2026-12-16']))
  it('all-day over three days', () =>
    expect(daysOf({ start: at('2026-12-18T00:00'), end: at('2026-12-21T00:00'), all_day: true })).toEqual(['2026-12-18', '2026-12-19', '2026-12-20']))
})

describe('busyDays', () => {
  it('every day touched', () => {
    const b = busyDays([
      { start: at('2026-12-15T10:00'), end: at('2026-12-15T11:00'), all_day: false },
      { start: at('2026-12-18T00:00'), end: at('2026-12-20T00:00'), all_day: true },
    ])
    expect([...b].sort()).toEqual(['2026-12-15', '2026-12-18', '2026-12-19'])
  })
})

describe('laneBars', () => {
  const week = weekDays(parseDate('2026-12-15'), 'monday') // Mon 14 – Sun 20
  it('spans and rows', () => {
    const bars = laneBars(week, [
      { id: 'hol', first: '2026-12-18', last: '2026-12-20' },
      { id: 'id', first: '2026-12-17', last: '2026-12-17' },
      { id: 'sat', first: '2026-12-19', last: '2026-12-19' },
    ])
    const by = Object.fromEntries(bars.map((b) => [b.item.id, [b.col, b.span, b.row]]))
    expect(by).toEqual({ hol: [4, 3, 0], id: [3, 1, 0], sat: [5, 1, 1] })
  })
  it('cut at the edges', () => {
    const [b] = laneBars(week, [{ id: 'long', first: '2026-12-10', last: '2026-12-30' }])
    expect([b.col, b.span, b.cutStart, b.cutEnd]).toEqual([0, 7, true, true])
  })
  it('leaves out what is outside', () => expect(laneBars(week, [{ id: 'x', first: '2026-12-21', last: '2026-12-22' }])).toEqual([]))
})

describe('snap and dragSpan', () => {
  it('snaps to 15 minutes', () => expect([snap(7), snap(8), snap(1439)]).toEqual([0, 15, 1440]))
  it('either direction', () => expect(dragSpan(15 * 60 + 25, 14 * 60 + 2)).toEqual({ from: 14 * 60, to: 15 * 60 + 30 }))
  it('at least a step', () => expect(dragSpan(600, 603)).toEqual({ from: 600, to: 615 }))
  it('not past midnight', () => expect(dragSpan(1435, 1440)).toEqual({ from: 1425, to: 1440 }))
  it('hhmm', () => expect(hhmm(14 * 60 + 5)).toBe('14:05'))
  it('blockEnd', () => expect([blockEnd(600), blockEnd(1410)]).toEqual([660, 1440]))
})

describe('upcoming', () => {
  const now = new Date('2026-12-15T17:59')
  const o = (id: string, s: string, e: string) => ({ id, start: at(s), end: at(e) })
  it('not ended, by start, at most n', () => {
    const list = [
      o('past', '2026-12-15T09:00', '2026-12-15T10:00'),
      o('later', '2026-12-17T10:00', '2026-12-17T11:00'),
      o('now', '2026-12-15T17:00', '2026-12-15T19:00'),
      o('soon', '2026-12-16T08:30', '2026-12-16T09:00'),
    ]
    expect(upcoming(list, now, 2).map((x) => x.id)).toEqual(['now', 'soon'])
  })
})

describe('toSchedule', () => {
  const t = (id: string, o: Partial<{ done: boolean; overdue: boolean; priority: number; date: string }> = {}) => ({
    id,
    done: o.done ?? false,
    overdue: o.overdue ?? false,
    priority: o.priority ?? 0,
    due: { date: o.date ?? '' },
  })
  it('late first, then by due date, then priority; blocked and done left out', () => {
    const list = [t('nodate'), t('p2', { priority: 2 }), t('late', { overdue: true, date: '2026-12-01' }), t('soon', { date: '2026-12-20' }), t('done', { done: true }), t('blocked')]
    expect(toSchedule(list, new Set(['blocked'])).map((x) => x.id)).toEqual(['late', 'soon', 'p2', 'nodate'])
  })
})

describe('countBy', () => {
  it('an event once', () =>
    expect(countBy([{ id: 'a', calendar: 'work' }, { id: 'a', calendar: 'work' }, { id: 'b', calendar: 'home' }])).toEqual({ work: 1, home: 1 }))
})

describe('readHidden', () => {
  it('reads a list', () => expect(readHidden('["a",1,"b"]')).toEqual(['a', 'b']))
  it('anything else is none', () => {
    expect(readHidden(null)).toEqual([])
    expect(readHidden('{')).toEqual([])
    expect(readHidden('{"a":1}')).toEqual([])
  })
})
