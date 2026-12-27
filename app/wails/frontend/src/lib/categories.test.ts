import { describe, expect, it } from 'vitest'
import { categoryChoices, categorized, categoryOptions } from './categories'

it('categoryOptions builds the tree with counts', () => {
  const got = categoryOptions([
    { name: 'Software Engineering / Tools', count: 3 },
    { name: 'Linux', count: 2 },
    { name: 'Software Engineering', count: 1 },
    { name: 'software engineering / Protocols', count: 1 },
    { name: 'Software', count: 4 },
  ])
  expect(got.map((o) => [o.name, o.depth, o.count])).toEqual([
    ['Linux', 0, 2],
    ['Software', 0, 4],
    ['Software Engineering', 0, 5],
    ['software engineering / Protocols', 1, 1],
    ['Software Engineering / Tools', 1, 3],
  ])
  expect(categoryOptions([])).toEqual([])
})

describe('categorized', () => {
  it.each([
    ['note', true],
    ['project', true],
    ['article', true],
    ['bookmark', true],
    ['feed', true],
    ['idea', false],
    ['memo', false],
    ['', false],
  ])('%s: %s', (t, want) => {
    expect(categorized(t)).toBe(want)
  })
})

describe('categoryChoices', () => {
  const options = categoryOptions([
    { name: 'Software / Go', count: 2 },
    { name: 'Home', count: 1 },
  ])
  it.each([
    ['', ['Home', 'Software', 'Software / Go'], ''],
    [' / ', ['Home', 'Software', 'Software / Go'], ''],
    ['go', ['Software / Go'], 'go'],
    ['software/go', ['Software / Go'], ''],
    ['Home / Garden', [], 'Home / Garden'],
  ])('%j', (typed, shown, create) => {
    const c = categoryChoices(options, typed)
    expect(c.shown.map((o) => o.name)).toEqual(shown)
    expect(c.create).toBe(create)
  })
})
