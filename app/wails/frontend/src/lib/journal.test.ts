import { describe, expect, it } from 'vitest'
import type { JournalDay } from './api'
import { activity, appendSection, byMonth, dayOf, hasHeading, missing, shiftDay, stats, type Day } from './journal'

describe('stats', () => {
  it('counts this year, the best streak and the days since the last entry', () => {
    const dates = ['2026-12-15', '2026-12-06', '2026-11-08', '2026-11-07', '2026-11-06', '2025-12-31', '2026-01-01']
    expect(stats(dates, '2026-12-17')).toEqual({ year: 6, best: 3, since: 2 })
  })
  it('runs across a year and ignores repeats', () => {
    expect(stats(['2025-12-31', '2026-01-01', '2026-01-01', '2026-01-02'], '2026-01-02')).toEqual({ year: 2, best: 3, since: 0 })
  })
  it('counts no future entry as the last one', () => {
    expect(stats(['2026-12-20', '2026-12-10'], '2026-12-17').since).toBe(7)
    expect(stats(['2026-12-20'], '2026-12-17').since).toBeNull()
  })
  it('is empty without entries', () => {
    expect(stats([], '2026-12-17')).toEqual({ year: 0, best: 0, since: null })
  })
  it('counts calendar days over a clock change', () => {
    expect(stats(['2026-10-24', '2026-10-25', '2026-10-26'], '2026-10-26').best).toBe(3)
  })
})

describe('byMonth', () => {
  it('groups entries by month, newest first', () => {
    const g = byMonth([{ date: '2026-12-15' }, { date: '2026-12-06' }, { date: '2026-11-08' }, { date: '2025-11-08' }])
    expect(g.map((m) => [m.month, m.entries.length])).toEqual([
      ['2026-12', 2],
      ['2026-11', 1],
      ['2025-11', 1],
    ])
    expect(byMonth([])).toEqual([])
  })
})

describe('sections', () => {
  const heading = (s: string) => ({ highlights: 'Highlights', grateful: 'Grateful for', tomorrow: 'Tomorrow' })[s] ?? s
  it('finds headings whatever their level and case', () => {
    expect(hasHeading('Text\n### grateful FOR\n- x', 'Grateful for')).toBe(true)
    expect(hasHeading('Grateful for', 'Grateful for')).toBe(false)
  })
  it('lists the sections the text lacks', () => {
    expect(missing('## Highlights\n\n## Tomorrow\n', heading)).toEqual(['grateful', 'lessons', 'people', 'health', 'ideas'])
  })
  it('appends a section after a blank line', () => {
    expect(appendSection('Day.\n\n', '## Ideas')).toEqual({ text: 'Day.\n\n## Ideas\n', cursor: 15 })
    expect(appendSection('', '## Ideas')).toEqual({ text: '## Ideas\n', cursor: 9 })
  })
})

describe('activity', () => {
  const labels = { heading: 'Activity', done: 'Done', edited: 'Edited', memos: 'Memos', events: 'Events' }
  const day: Day = {
    date: '2026-12-15',
    done: [
      { id: 'T1', type: 'task', title: 'Defrost fridge', ref: 'dav:calendars/home/t1', time: '09:00' },
      { id: 'T2', type: 'task', title: 'Test', ref: 'dav:calendars/home/t2', time: '10:00' },
    ],
    edited: [{ id: 'N1', type: 'note', title: 'Neovim [draft]', ref: 'N1' }],
    memos: [],
    events: [
      { id: 'E1', type: 'event', title: 'Dentist', ref: 'dav:calendars/work/e1', time: '14:00' },
      { id: 'E2', type: 'event', title: '', ref: 'dav:calendars/work/e2' },
    ],
    on_this_day: [],
    last: null,
  }
  it('writes one line per kind with wikilinks', () => {
    expect(activity(day, labels)).toBe('## Activity\n- Done: [[dav:calendars/home/t1|Defrost fridge]], [[dav:calendars/home/t2|Test]]\n- Edited: [[N1|Neovim draft]]\n- Events: [[dav:calendars/work/e1|Dentist]] 14:00, [[dav:calendars/work/e2]]')
  })
  it('reads missing lists as empty', () => {
    const raw: JournalDay = { date: '2026-12-15', done: null, edited: null, memos: null, events: null, on_this_day: null, last: null }
    expect(activity(dayOf(raw), labels)).toBe('')
    expect(dayOf(raw).on_this_day).toEqual([])
  })
  it('is empty on a quiet day', () => {
    expect(activity({ ...day, done: [], edited: [], events: [] }, labels)).toBe('')
  })
})

describe('shiftDay', () => {
  it('moves across months', () => {
    expect(shiftDay('2026-12-31', 1)).toBe('2027-01-01')
    expect(shiftDay('2026-03-01', -1)).toBe('2026-02-28')
  })
})
