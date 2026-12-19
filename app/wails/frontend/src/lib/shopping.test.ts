import { describe, expect, it } from 'vitest'
import { allLists, openTab, shoppingColumns } from './shopping'

describe('openTab', () => {
  const lists = [{ slug: 'groceries' }, { slug: 'diy' }]
  const one = [{ slug: 'groceries' }]
  const cases: [string, { slug: string }[], string | null, string][] = [
    ['the list last picked', lists, 'diy', 'diy'],
    ['all lists, last picked', lists, allLists, allLists],
    ['all lists when none was picked', lists, null, allLists],
    ['all lists when the last is gone', lists, 'pharmacy', allLists],
    ['the only list', one, null, 'groceries'],
    ['the only list, even after all lists', one, allLists, 'groceries'],
    ['none without lists', [], 'diy', ''],
  ]
  for (const [name, ls, last, want] of cases) it(name, () => expect(openTab(ls, last)).toBe(want))
})

describe('shoppingColumns', () => {
  const lists = [{ slug: 'food' }, { slug: 'house' }, { slug: 'empty' }]
  const since = new Date('2026-12-14T00:00:00Z')
  const task = (id: string, list: string, summary: string, done = false, completed = '', status = '') => ({ id, list, summary, done, completed, status })
  const tasks = [
    task('1', 'food', 'milk'),
    task('2', 'food', 'Bread'),
    task('3', 'food', 'eggs', true, '2026-12-15T10:00:00Z'),
    task('4', 'food', 'jam', true, '2026-12-18T10:00:00Z'),
    task('5', 'food', 'old', true, '2026-12-01T10:00:00Z'),
    task('6', 'house', 'bulbs'),
    task('7', 'house', 'nails', false, '', 'CANCELLED'),
    task('8', 'other', 'not a shopping list'),
  ]
  const cols = shoppingColumns(lists, tasks, since, 'en')

  it('keeps the lists in order, one column each', () => expect(cols.map((c) => c.list.slug)).toEqual(['food', 'house', 'empty']))
  it('sorts what is left to buy by name', () => expect(cols[0].open.map((x) => x.summary)).toEqual(['Bread', 'milk']))
  it('shows this week’s purchases, newest first', () => expect(cols[0].bought.map((x) => x.id)).toEqual(['4', '3']))
  it('leaves out cancelled entries and other lists', () => {
    expect(cols[1].open.map((x) => x.id)).toEqual(['6'])
    expect(cols[2]).toMatchObject({ open: [], bought: [] })
  })
})
