import { describe, expect, it } from 'vitest'
import {
  ageOf,
  boughtSince,
  daysBetween,
  firstTab,
  hourMarks,
  mergeBuys,
  nextType,
  nowAt,
  onDay,
  place,
  splitTasks,
  weekStrip,
  withHeading,
} from './today'

const task = (id: string, date: string, overdue = false, time = '', done = false) => ({ id, due: { date, time }, overdue, done })

describe('splitTasks', () => {
  const today = '2026-12-16'
  const tasks = [
    task('late2', '2026-12-12', true),
    task('late1', '2026-10-31', true),
    task('now-timed-late', '2026-12-16', true, '08:00'),
    task('now', '2026-12-16'),
    task('now-timed', '2026-12-16', false, '18:00'),
    task('soon', '2026-12-18'),
    task('week', '2026-12-23'),
    task('later', '2026-12-24'),
    task('none', ''),
    task('done', '2026-12-16', false, '', true),
  ]
  const s = splitTasks(tasks, today)
  it('puts overdue first, oldest first, today’s late ones included', () => {
    expect(s.overdue.map((t) => t.id)).toEqual(['late1', 'late2', 'now-timed-late'])
  })
  it('puts today’s by time, untimed last', () => {
    expect(s.today.map((t) => t.id)).toEqual(['now-timed', 'now'])
  })
  it('looks a week ahead, soonest first', () => {
    expect(s.upcoming.map((t) => t.id)).toEqual(['soon', 'week'])
  })
  it('opens the first tab with tasks', () => {
    expect(firstTab(s)).toBe('overdue')
    expect(firstTab({ overdue: [], today: [], upcoming: [1] })).toBe('upcoming')
    expect(firstTab({ overdue: [], today: [], upcoming: [] })).toBe('today')
  })
})

describe('ageOf', () => {
  it.each([
    ['2026-12-16', null],
    ['2026-12-17', null],
    ['2026-12-15', { n: 1, unit: 'd' }],
    ['2026-12-03', { n: 13, unit: 'd' }],
    ['2026-12-02', { n: 2, unit: 'w' }],
    ['2026-11-08', { n: 5, unit: 'w' }],
    ['2026-10-17', { n: 2, unit: 'mo' }],
    ['2025-01-01', { n: 23, unit: 'mo' }],
    ['2024-12-01', { n: 2, unit: 'y' }],
  ])('%s → %j', (d, want) => {
    expect(ageOf(d, '2026-12-16')).toEqual(want)
  })
  it('counts calendar days across a DST change', () => {
    expect(daysBetween('2026-10-24', '2026-10-26')).toBe(2)
  })
})

describe('place', () => {
  const day = new Date(2026, 11, 16)
  const iso = (h: number, m = 0) => new Date(2026, 11, 16, h, m).toISOString()
  const ev = (id: string, s: string, e: string, all_day = false) => ({ id, start: s, end: e, all_day })
  const from = 8 * 60
  const to = 22 * 60
  it('places, cuts and leaves out', () => {
    const got = place(
      [
        ev('in', iso(10), iso(12)),
        ev('early', iso(6), iso(9)),
        ev('before', iso(6), iso(7)),
        ev('touching', iso(7), iso(8)),
        ev('after', iso(22), iso(23)),
        ev('allday', iso(0), iso(0), true),
        ev('point', iso(15), iso(15)),
      ],
      day,
      from,
      to,
    )
    expect(got.map((p) => [p.ev.id, Math.round(p.top * 100) / 100, Math.round(p.height * 100) / 100])).toEqual([
      ['in', 14.29, 14.29],
      ['early', 0, 7.14],
      ['point', 50, 0],
    ])
  })
  it('places nothing in an empty window', () => {
    expect(place([ev('in', iso(10), iso(12))], day, 600, 600)).toEqual([])
  })
})

describe('nowAt and hourMarks', () => {
  it('places now', () => {
    expect(nowAt(new Date(2026, 11, 16, 15, 0), 480, 1320)).toBe(50)
    expect(nowAt(new Date(2026, 11, 16, 7, 0), 480, 1320)).toBeNull()
  })
  it('marks every two hours from the first whole hour', () => {
    expect(hourMarks(480, 1320)).toEqual([480, 600, 720, 840, 960, 1080, 1200, 1320])
    expect(hourMarks(390, 600)).toEqual([420, 540])
  })
})

describe('weekStrip', () => {
  it('is the week ending today', () => {
    const s = weekStrip(['2026-12-10', '2026-12-16', '2026-11-01'], '2026-12-16')
    expect(s.map((d) => d.date)).toEqual(['2026-12-10', '2026-12-11', '2026-12-12', '2026-12-13', '2026-12-14', '2026-12-15', '2026-12-16'])
    expect(s.filter((d) => d.has).map((d) => d.date)).toEqual(['2026-12-10', '2026-12-16'])
    expect(s.filter((d) => d.today).map((d) => d.date)).toEqual(['2026-12-16'])
  })
})

describe('withHeading', () => {
  it('adds a heading after the text', () => {
    expect(withHeading('', 'Highlights')).toEqual({ text: '## Highlights\n\n', cursor: 15 })
    expect(withHeading('Good day.\n\n', 'Tomorrow').text).toBe('Good day.\n\n## Tomorrow\n\n')
  })
  it('goes to a heading already there', () => {
    const r = withHeading('a\n## Tomorrow\nb', 'Tomorrow')
    expect(r.text).toBe('a\n## Tomorrow\nb')
    expect(r.cursor).toBe(13)
  })
})

describe('mergeBuys', () => {
  it('merges the same thing, case and spaces aside, alphabetically', () => {
    const got = mergeBuys([
      { id: '1', summary: 'Tuyaux  karcher', list: 'home' },
      { id: '2', summary: 'batteries', list: 'home' },
      { id: '3', summary: 'tuyaux karcher ', list: 'garden' },
      { id: '4', summary: '  ', list: 'home' },
      { id: '5', summary: 'Armoire', list: 'garden' },
    ])
    expect(got.map((b) => [b.summary, b.ids, b.lists])).toEqual([
      ['Armoire', ['5'], ['garden']],
      ['batteries', ['2'], ['home']],
      ['Tuyaux  karcher', ['1', '3'], ['home', 'garden']],
    ])
  })
})

describe('boughtSince', () => {
  it('counts completed entries since a time', () => {
    const since = new Date('2026-12-14T00:00:00Z')
    expect(
      boughtSince(
        [
          { done: true, completed: '2026-12-15T10:00:00Z' },
          { done: true, completed: '2026-12-13T10:00:00Z' },
          { done: false },
          { done: true },
        ],
        since,
      ),
    ).toBe(1)
  })
})

describe('nextType', () => {
  it('goes round', () => {
    expect(nextType('memo')).toBe('task')
    expect(nextType('note')).toBe('memo')
    expect(nextType('memo', true)).toBe('note')
  })
})

describe('onDay', () => {
  const at = (d: number, h: number) => new Date(2026, 11, d, h).toISOString()
  const day = new Date(2026, 11, 16)
  it.each([
    ['in the day', at(16, 10), at(16, 11), true],
    ['ends at midnight before', at(15, 22), at(16, 0), false],
    ['runs past midnight into it', at(15, 22), at(16, 1), true],
    ['starts at midnight after', at(17, 0), at(17, 1), false],
    ['all day on it', at(16, 0), at(17, 0), true],
    ['all day the day before', at(15, 0), at(16, 0), false],
    ['all day over several days', at(14, 0), at(18, 0), true],
    ['no length, in it', at(16, 9), at(16, 9), true],
    ['no length, at midnight after', at(17, 0), at(17, 0), false],
  ])('%s', (_, s, e, want) => {
    expect(onDay({ start: s, end: e }, day)).toBe(want)
  })
})
