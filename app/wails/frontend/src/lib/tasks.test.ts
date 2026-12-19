import { describe, expect, it } from 'vitest'
import { asBoardView, asView, doneSince, dueRel, firstOverdue, inView, matches, priorityTone, repeatFreq, tagsOf, viewCounts } from './tasks'

const today = '2026-12-17'
const task = (o: Partial<{ done: boolean; overdue: boolean; date: string; completed: string }> = {}) => ({
  done: o.done ?? false,
  overdue: o.overdue ?? false,
  due: { date: o.date ?? '' },
  completed: o.completed,
})

describe('inView', () => {
  const cases: [string, ReturnType<typeof task>, string[]][] = [
    ['no date', task(), ['open', 'nodate']],
    ['due today', task({ date: today }), ['open', 'today']],
    ['late today (a time past)', task({ date: today, overdue: true }), ['open', 'overdue']],
    ['late', task({ date: '2026-11-08', overdue: true }), ['open', 'overdue']],
    ['tomorrow', task({ date: '2026-12-18' }), ['open', 'upcoming']],
    ['in 7 days', task({ date: '2026-12-24' }), ['open', 'upcoming']],
    ['in 8 days', task({ date: '2026-12-25' }), ['open']],
    ['done', task({ done: true, date: '2026-11-08' }), ['done']],
  ]
  for (const [name, t, want] of cases) {
    it(name, () => {
      const got = (['open', 'today', 'overdue', 'upcoming', 'nodate', 'done'] as const).filter((v) => inView(t, v, today))
      expect(got).toEqual(want)
    })
  }
})

describe('viewCounts', () => {
  it('counts each tab', () => {
    const c = viewCounts([task(), task({ date: today }), task({ done: true }), task({ date: '2026-12-01', overdue: true })], today)
    expect(c).toEqual({ open: 3, today: 1, overdue: 1, upcoming: 0, nodate: 1, done: 1 })
  })
})

describe('asView', () => {
  it('reads a tab', () => expect(asView('done')).toBe('done'))
  it('falls back to open', () => {
    expect(asView(undefined)).toBe('open')
    expect(asView('all')).toBe('open')
  })
})

describe('dueRel', () => {
  it('late by weeks', () => expect(dueRel(task({ date: '2026-11-08', overdue: true }), today)).toEqual({ kind: 'late', age: { n: 5, unit: 'w' } }))
  it('late today', () => expect(dueRel(task({ date: today, overdue: true }), today)).toEqual({ kind: 'late', age: { n: 0, unit: 'd' } }))
  it('today', () => expect(dueRel(task({ date: today }), today)).toEqual({ kind: 'today' }))
  it('tomorrow', () => expect(dueRel(task({ date: '2026-12-18' }), today)).toEqual({ kind: 'tomorrow' }))
  it('in days', () => expect(dueRel(task({ date: '2027-01-01' }), today)).toEqual({ kind: 'in', days: 15 }))
  it('none', () => {
    expect(dueRel(task(), today)).toEqual({ kind: 'none' })
    expect(dueRel(task({ done: true, date: '2026-12-01' }), today)).toEqual({ kind: 'none' })
  })
})

describe('matches', () => {
  const t = { summary: 'Configure homelab backups', priority: 1, tags: ['Homelab', 'backup'] }
  const f = { text: '', priority: 0, tag: '' }
  it('every word, case aside', () => {
    expect(matches(t, { ...f, text: 'BACKUPS home' })).toBe(true)
    expect(matches(t, { ...f, text: 'backups nas' })).toBe(false)
  })
  it('priority', () => {
    expect(matches(t, { ...f, priority: 1 })).toBe(true)
    expect(matches(t, { ...f, priority: 2 })).toBe(false)
  })
  it('tag, case aside', () => {
    expect(matches(t, { ...f, tag: 'homelab' })).toBe(true)
    expect(matches({ ...t, tags: null }, { ...f, tag: 'homelab' })).toBe(false)
  })
})

describe('tagsOf', () => {
  it('each once, sorted', () => expect(tagsOf([{ tags: ['b', 'A'] }, { tags: ['a', 'c'] }, { tags: null }])).toEqual(['A', 'b', 'c']))
})

describe('doneSince', () => {
  it('keeps the done ones completed since', () => {
    const since = new Date('2026-12-14T00:00:00Z')
    const ts = [
      task({ done: true, completed: '2026-12-15T10:00:00Z' }),
      task({ done: true, completed: '2026-12-01T10:00:00Z' }),
      task({ done: true }),
      task({ completed: '2026-12-15T10:00:00Z' }),
    ]
    expect(doneSince(ts, since)).toEqual([ts[0]])
  })
})

describe('priorityTone', () => {
  it('tones', () => expect([0, 1, 2, 3, 4, 9].map(priorityTone)).toEqual(['', 'p1', 'p2', 'p3', 'low', 'low']))
})

describe('asBoardView', () => {
  it('board unless list', () => {
    expect(asBoardView('list')).toBe('list')
    expect(asBoardView(null)).toBe('board')
  })
})

describe('repeatFreq', () => {
  it('plain frequencies', () => {
    expect(repeatFreq('FREQ=WEEKLY')).toBe('weekly')
    expect(repeatFreq('freq=daily;interval=1')).toBe('daily')
  })
  it('custom rules', () => {
    expect(repeatFreq('FREQ=WEEKLY;BYDAY=MO,WE')).toBe('custom')
    expect(repeatFreq('FREQ=MONTHLY;INTERVAL=2')).toBe('custom')
  })
  it('none', () => expect(repeatFreq(' ')).toBe(''))
})

describe('firstOverdue', () => {
  const t = (id: string, date: string, overdue = true) => ({ id, overdue, due: { date } })
  it.each([
    ['none late', [t('a', '2026-12-20', false)], undefined],
    ['the only one', [t('a', '2026-12-01')], 'a'],
    ['the oldest', [t('a', '2026-12-10'), t('b', '2026-12-02'), t('c', '2026-12-05')], 'b'],
    ['first of a day', [t('a', '2026-12-02'), t('b', '2026-12-02')], 'a'],
    ['not a task not late', [t('a', '2026-11-01', false), t('b', '2026-12-02')], 'b'],
    ['empty', [], undefined],
  ])('%s', (_, tasks, want) => {
    expect(firstOverdue(tasks)?.id).toBe(want)
  })
})
