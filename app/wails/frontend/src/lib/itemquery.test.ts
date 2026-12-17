import { describe, expect, it } from 'vitest'
import { defaultName, filterOf, filterQuery, hasFilter, isSavedRoute, moved, periodRange, removed, renamed, savedHref } from './itemquery'

// Wednesday 16 December 2026, 15:30 local time.
const now = new Date(2026, 11, 16, 15, 30)

describe('periodRange', () => {
  it.each([
    ['today', new Date(2026, 11, 16), new Date(2026, 11, 17)],
    ['week', new Date(2026, 11, 14), new Date(2026, 11, 21)],
    ['month', new Date(2026, 11, 1), new Date(2027, 0, 1)],
    ['year', new Date(2026, 0, 1), new Date(2027, 0, 1)],
  ])('%s', (p, from, before) => {
    expect(periodRange(p, now)).toEqual({ from, before })
  })
  it('starts the week on the day asked for', () => {
    expect(periodRange('week', now, 'sunday')?.from).toEqual(new Date(2026, 11, 13))
  })
  it('is null for no period or an unknown one', () => {
    expect(periodRange('', now)).toBeNull()
    expect(periodRange('decade', now)).toBeNull()
  })
})

describe('filterOf', () => {
  it('reads every key of the query', () => {
    const f = filterOf('note', { tag: 'linux', notebook: 'work', category: 'Software', status: 'active', archived: 'include', only: 'pinned', period: 'month' }, now)
    expect(f).toMatchObject({
      type: 'note',
      boards: 'exclude',
      tags: ['linux'],
      notebook: 'work',
      category: 'Software',
      no_category: false,
      status: 'active',
      archived: 'include',
      pinned: true,
      updated_from: new Date(2026, 11, 1).toISOString(),
      updated_before: new Date(2027, 0, 1).toISOString(),
    })
  })
  it('lists whiteboards as notes, alone', () => {
    expect(filterOf('board', {}, now)).toMatchObject({ type: 'note', boards: 'only' })
    expect(filterOf('note', { text: 'neovim lua' }, now)).toMatchObject({ text: 'neovim lua' })
    expect(filterOf('note', {}, now)).toMatchObject({ text: '' })
    expect(filterOf('', {}, now)).toMatchObject({ type: '', boards: '' })
  })
  it('lets no category win over a category', () => {
    expect(filterOf('note', { category: 'Software', uncategorized: '1' }, now)).toMatchObject({ category: '', no_category: true })
  })
  it('leaves an empty query unfiltered', () => {
    expect(filterOf('memo', {}, now)).toMatchObject({ tags: [], pinned: false, no_category: false, updated_from: '', updated_before: '' })
  })
})

describe('filterQuery', () => {
  it('keeps only what filters, sorted', () => {
    expect(filterQuery({ tag: 'linux', id: '01ABC', sort: 'title', pinned: 'top', edit: 'x', period: 'month' })).toBe('period=month&tag=linux')
    expect(filterQuery(new URLSearchParams('tag=linux&period=month'))).toBe('period=month&tag=linux')
    expect(filterQuery({ tag: '', id: '1' })).toBe('')
  })
  it('tells whether a list is filtered', () => {
    expect(hasFilter({ id: '1', sort: 'title' })).toBe(false)
    expect(hasFilter({ only: 'pinned' })).toBe(true)
  })
})

describe('saved filters', () => {
  const f = { id: 'A', name: '#linux · this month', type: '', query: 'tag=linux&period=month' }
  it('opens its list', () => {
    expect(savedHref(f)).toBe('#/items?tag=linux&period=month')
    expect(savedHref({ type: 'note', query: '?uncategorized=1' })).toBe('#/items/note?uncategorized=1')
    expect(savedHref({ type: 'board', query: '' })).toBe('#/items/board')
  })
  it('is the list shown whatever the order and the selection', () => {
    expect(isSavedRoute('items', [], { period: 'month', tag: 'linux', id: '01X' }, f)).toBe(true)
    expect(isSavedRoute('items', ['note'], { period: 'month', tag: 'linux' }, f)).toBe(false)
    expect(isSavedRoute('items', [], { tag: 'linux' }, f)).toBe(false)
    expect(isSavedRoute('tasks', [], { period: 'month', tag: 'linux' }, f)).toBe(false)
  })
  const list = [f, { ...f, id: 'B', name: 'Pinned' }, { ...f, id: 'C', name: 'No category' }]
  it('is renamed, removed and moved in a new list', () => {
    expect(renamed(list, 'B', 'Pins').map((x) => x.name)).toEqual(['#linux · this month', 'Pins', 'No category'])
    expect(removed(list, 'A').map((x) => x.id)).toEqual(['B', 'C'])
    expect(moved(list, 'B', -1).map((x) => x.id)).toEqual(['B', 'A', 'C'])
    expect(moved(list, 'B', 1).map((x) => x.id)).toEqual(['A', 'C', 'B'])
    expect(moved(list, 'A', -1)).toBe(list)
    expect(moved(list, 'C', 1)).toBe(list)
    // The list itself is left as it was.
    expect(list.map((x) => x.name)).toEqual(['#linux · this month', 'Pinned', 'No category'])
  })
})

describe('defaultName', () => {
  const types = (t: string) => ({ note: 'Notes', board: 'Whiteboards' })[t] ?? t
  it.each([
    ['', { tag: 'linux', period: 'month' }, '#linux · this month'],
    ['', { only: 'pinned' }, 'Pinned'],
    ['note', { uncategorized: '1' }, 'No category'],
    ['note', {}, 'Notes'],
    ['board', { notebook: 'work' }, 'Whiteboards · Work'],
    ['', {}, 'All items'],
    ['', { category: 'Software / Go', period: 'week' }, 'Software / Go · this week'],
    ['note', { text: 'lua', tag: 'dev' }, '“lua” · #dev'],
  ])('%s %j → %s', (type, q, want) => {
    expect(defaultName(type, q as Record<string, string>, types, (s) => s[0].toUpperCase() + s.slice(1))).toBe(want)
  })
})
