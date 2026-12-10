import { describe, expect, it } from 'vitest'
import { filterItems, fold, step, windowTitle } from './quicklist'

const items = [
  { title: 'Groceries', excerpt: 'milk, eggs', tags: ['home'] },
  { title: 'Été au lac', excerpt: 'camping', tags: [], category: 'travel' },
  { title: 'Go notes', excerpt: 'generics and errors', tags: ['go', 'dev'] },
]

describe('fold', () => {
  it('lowercases and drops accents', () => {
    expect(fold('Été À')).toBe('ete a')
  })
})

describe('filterItems', () => {
  const titles = (q: string) => filterItems(items, q).map((i) => i.title)
  it.each([
    ['', ['Groceries', 'Été au lac', 'Go notes']],
    ['   ', ['Groceries', 'Été au lac', 'Go notes']],
    ['ete', ['Été au lac']],
    ['MILK', ['Groceries']],
    ['travel', ['Été au lac']],
    ['#go', ['Go notes']],
    ['#dev errors', ['Go notes']],
    ['go milk', []],
    ['o', ['Groceries', 'Go notes']],
  ])('%j', (q, want) => {
    expect(titles(q)).toEqual(want)
  })
})

describe('step', () => {
  it.each([
    [0, 1, 3, 1],
    [2, 1, 3, 2],
    [0, -1, 3, 0],
    [-1, 1, 3, 0],
    [-1, -1, 3, 2],
    [5, 1, 3, 0],
    [0, 1, 0, -1],
  ])('step(%i, %i, %i) = %i', (i, d, n, want) => {
    expect(step(i, d, n)).toBe(want)
  })
})

describe('windowTitle', () => {
  it.each([
    ['Memos', 'Memos — Life'],
    ['', 'Life'],
    ['  first line  \nsecond', 'first line — Life'],
    ['a   b\tc', 'a b c — Life'],
    ['one two three four', 'one two… — Life', 10],
    ['abcdefghijklmnop', 'abcdefghij… — Life', 10],
  ])('%j', (what, want, max = 60) => {
    expect(windowTitle(what as string, max as number)).toBe(want)
  })
})
