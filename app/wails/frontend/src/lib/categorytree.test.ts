import { describe, expect, it } from 'vitest'
import type { CategoryNode, ItemSummary } from './api'
import { dropTarget, joinPath, levelOf, openTo, parentOf, renamed, shownItems, treeKey, treeRows, under } from './categorytree'
import { categoryProblem, normalizeCategory } from './categories'

const node = (path: string, children: CategoryNode[] = [], empty = false): CategoryNode => ({
  name: levelOf(path), path, count: 0, total: 0, empty, children,
})
const item = (id: string, category = ''): ItemSummary =>
  ({ id, type: 'note', title: id, notebook: 'inbox', tags: [], pinned: false, archived: false, published: false, board: false, category, created: '', updated: '', excerpt: '' }) as ItemSummary

describe('treeRows', () => {
  const nodes = [node('Drafts', [], true), node('Home', [node('Home / Garden', [node('Home / Garden / Tools')])])]
  const items = [item('bills', 'Home'), item('rake', 'Home / Garden'), item('saw', 'home / garden / tools'), item('loose'), item('stale', 'Gone')]
  const show = (open: string[]) => treeRows(nodes, items, new Set(open)).map((r) => `${'.'.repeat(r.depth)}${r.name} ${r.kind === 'item' ? '' : r.count}${r.open ? ' open' : ''}${r.empty ? ' empty' : ''}`.trim())

  it('shows the top level closed', () => {
    expect(show([])).toEqual(['Drafts 0 empty', 'Home 3', 'No category 2'])
  })
  it('opens categories: lower categories before items', () => {
    expect(show(['c:home', 'c:home / garden', 'none'])).toEqual([
      'Drafts 0 empty', 'Home 3 open', '.Garden 2 open', '..Tools 1', '..rake', '.bills', 'No category 2 open', '.loose', '.stale',
    ])
  })
  it('a closed parent hides its open children', () => {
    expect(show(['c:home / garden'])).toEqual(['Drafts 0 empty', 'Home 3', 'No category 2'])
  })
  it('marks what can open', () => {
    const rows = treeRows(nodes, [], new Set())
    expect(rows.map((r) => [r.name, r.parent])).toEqual([['Drafts', false], ['Home', true]])
  })
  it('lists the shown items in order', () => {
    expect(shownItems(treeRows(nodes, items, new Set(['c:home', 'none'])))).toEqual(['bills', 'loose', 'stale'])
  })
})

describe('paths', () => {
  it('levels and parents', () => {
    expect(levelOf('a / b / c')).toBe('c')
    expect(parentOf('a / b / c')).toBe('a / b')
    expect(parentOf('a')).toBe('')
    expect(joinPath('', 'a')).toBe('a')
    expect(joinPath('a', 'b')).toBe('a / b')
    expect(under('Home / Garden', 'home')).toBe(true)
    expect(under('Homes', 'Home')).toBe(false)
    expect(under('Home', '')).toBe(false)
    expect(treeKey('Home')).toBe('c:home')
    expect(treeKey('')).toBe('none')
  })
  it.each([
    ['Home / Garden', 'Work', 'Work / Garden'],
    ['Home / Garden', '', 'Garden'],
    ['Home', 'Work / Old', 'Work / Old / Home'],
    ['Home', 'Home', null],
    ['Home', 'home / garden', null],
    ['Home / Garden', 'HOME', null],
    ['Home', '', null],
  ])('dropTarget(%s, %s) = %s', (from, onto, want) => {
    expect(dropTarget(from, onto)).toBe(want)
  })
  it('opens the levels above', () => {
    expect([...openTo(new Set(['none']), 'A / B / C')]).toEqual(['none', 'c:a', 'c:a / b'])
  })
  it('moves the open categories with a move', () => {
    expect([...renamed(new Set(['c:home', 'c:home / garden', 'c:work', 'none']), 'Home', 'Old / House')]).toEqual([
      'c:old / house', 'c:old / house / garden', 'c:work', 'none',
    ])
  })
})

describe('normalizeCategory', () => {
  it.each([
    ['software engineering/ tools', 'software engineering / tools'],
    ['  a  b /  / c ', 'a b / c'],
    [' / ', ''],
  ])('%s', (s, want) => expect(normalizeCategory(s)).toBe(want))
  it('problems', () => {
    expect(categoryProblem('Home')).toBe('')
    expect(categoryProblem('a\u0001b')).not.toBe('')
    expect(categoryProblem('x'.repeat(201))).not.toBe('')
  })
})
