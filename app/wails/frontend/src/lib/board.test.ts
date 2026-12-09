import { describe, expect, it } from 'vitest'
import type { Collection, Task } from './api'
import { choices, chosenIDs, columns, dragData, dropped, moved } from './board'

const list = (id: string, name = id.toUpperCase()): Collection => ({ id, slug: id, name })
const task = (id: string, l: string): Task =>
  ({ id, list: l, summary: id, status: 'NEEDS-ACTION', done: false, priority: 0, due: { date: '', time: '' }, overdue: false }) as Task

describe('columns', () => {
  it('puts tasks in their list, in order, leaving out lists not shown', () => {
    const cs = columns([list('work'), list('home')], [task('a', 'home'), task('b', 'work'), task('c', 'home'), task('d', 'trips')])
    expect(cs.map((c) => [c.list.slug, c.tasks.map((t) => t.id)])).toEqual([
      ['work', ['b']],
      ['home', ['a', 'c']],
    ])
  })
  it('keeps empty columns', () => {
    expect(columns([list('work')], [])).toEqual([{ list: list('work'), tasks: [] }])
  })
})

describe('drag data', () => {
  it('round-trips', () => {
    expect(dropped(dragData(task('a', 'home')))).toEqual({ id: 'a', list: 'home' })
  })
  it.each([[''], ['text'], ['{}'], ['{"id":"","list":"x"}'], ['{"id":1,"list":"x"}'], ['null']])('ignores %s', (d) => {
    expect(dropped(d)).toBeNull()
  })
})

describe('choices', () => {
  const all = [list('work', 'Work'), list('home', 'Home'), list('school', 'School')]
  it('lists the shown ones in order, then the others by name', () => {
    const cs = choices(all, [list('work', 'Work')])
    expect(cs.map((c) => [c.list.id, c.on])).toEqual([
      ['work', true],
      ['home', false],
      ['school', false],
    ])
    expect(chosenIDs(cs)).toEqual(['work'])
  })
  it('moves one up or down', () => {
    const cs = choices(all, all)
    expect(chosenIDs(moved(cs, 2, -1))).toEqual(['work', 'school', 'home'])
    expect(chosenIDs(moved(cs, 0, 1))).toEqual(['home', 'work', 'school'])
  })
  it.each([
    [0, -1],
    [2, 1],
    [5, -1],
  ])('leaves them at %i by %i', (i, d) => {
    const cs = choices(all, all)
    expect(moved(cs, i, d)).toBe(cs)
  })
})
