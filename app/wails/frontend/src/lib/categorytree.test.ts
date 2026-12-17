import { describe, expect, it } from 'vitest'
import type { CategoryNode, ItemSummary } from './api'
import { allPaths, dropTarget, inMatches, joinPath, levelOf, marks, mergeTargets, openTo, parentOf, renamed, treeKey, treeMove, treeShown, under, type TreeRow } from './categorytree'
import { categoryProblem, normalizeCategory } from './categories'

const node = (path: string, children: CategoryNode[] = [], empty = false): CategoryNode => ({
  name: levelOf(path), path, count: 0, total: 0, empty, children,
})
const item = (id: string, category = ''): ItemSummary =>
  ({ id, type: 'note', title: id, notebook: 'inbox', tags: [], pinned: false, archived: false, published: false, board: false, category, created: '', updated: '', excerpt: '' }) as ItemSummary

describe('treeShown', () => {
  // Drafts is empty (made on this device), Home / Old holds nothing.
  const nodes = [
    node('Drafts', [], true),
    node('Home', [node('Home / Garden', [node('Home / Garden / Tools')]), node('Home / Old', [node('Home / Old / Box')])]),
    node('Work'),
  ]
  const items = [item('bills', 'Home'), item('rake', 'Home / Garden'), item('saw', 'home / garden / tools'), item('memo', 'Work'), item('loose')]
  const show = (rows: TreeRow[]) =>
    rows.map((r) => `${'.'.repeat(r.depth)}${r.name} ${r.count}${r.open ? ' open' : ''}${r.parent ? ' >' : ''}${r.match ? ' *' : ''}`)

  it('shows the top level closed, counts with the levels below', () => {
    const v = treeShown(nodes, items, new Set())
    expect(show(v.rows)).toEqual(['Drafts 0', 'Home 3 >', 'Work 1'])
    expect([v.all, v.emptyCount, v.matches]).toEqual([7, 3, 0])
  })
  it('opens categories', () => {
    const v = treeShown(nodes, items, new Set(['c:home', 'c:home / garden']))
    expect(show(v.rows)).toEqual(['Drafts 0', 'Home 3 open >', '.Garden 2 open >', '..Tools 1', '.Old 0 >', 'Work 1'])
  })
  it('a closed parent hides its open children', () => {
    expect(show(treeShown(nodes, items, new Set(['c:home / garden'])).rows)).toEqual(['Drafts 0', 'Home 3 >', 'Work 1'])
  })
  it('hide empty folds the empties away, to be shown by their path', () => {
    const open = new Set(['c:home', 'c:home / old'])
    const v = treeShown(nodes, items, open, { hideEmpty: true })
    expect(show(v.rows)).toEqual(['Home 3 open >', '.Garden 2 >', 'Work 1'])
    expect(v.empties).toEqual([])
    expect(v.emptyCount).toBe(3)
    const w = treeShown(nodes, items, open, { hideEmpty: true, showEmpties: true })
    expect(show(w.empties)).toEqual(['Drafts 0', 'Home / Old 0 open >', '.Box 0'])
  })
  it('counts follow the items given', () => {
    expect(show(treeShown(nodes, [item('memo', 'Work')], new Set(), { hideEmpty: true }).rows)).toEqual(['Work 1'])
  })
  it('a search keeps the levels above a match open, and what is below a match', () => {
    const v = treeShown(nodes, items, new Set(), { query: ' OL ' })
    expect(show(v.rows)).toEqual(['Home 3 open >', '.Garden 2 open >', '..Tools 1 *', '.Old 0 > *'])
    expect(v.matches).toBe(2)
  })
  it('below a match the tree is as usual', () => {
    const v = treeShown(nodes, items, new Set(['c:home']), { query: 'home', hideEmpty: true })
    expect(show(v.rows)).toEqual(['Home 3 open > *', '.Garden 2 >', '.Old 0 >'])
  })
  it('a search with no match shows nothing', () => {
    expect(treeShown(nodes, items, new Set(), { query: 'zzz' }).rows).toEqual([])
  })
})

describe('inMatches', () => {
  it('lists the items in matching categories and below', () => {
    const nodes = [node('Home', [node('Home / Garden')]), node('Work')]
    const items = [item('bills', 'Home'), item('rake', 'Home / Garden'), item('memo', 'Work'), item('loose')]
    const rows = treeShown(nodes, items, new Set(), { query: 'gar' }).rows
    expect(inMatches(items, rows).map((it) => it.id)).toEqual(['rake'])
    expect(inMatches(items, treeShown(nodes, items, new Set(), { query: 'home' }).rows).map((it) => it.id)).toEqual(['bills', 'rake'])
    expect(inMatches(items, treeShown(nodes, items, new Set()).rows)).toEqual([])
  })
})

describe('marks', () => {
  it.each([
    ['Computer Graphics', 'comp', '[Comp]uter Graphics'],
    ['Home and home', 'HOME', '[Home] and [home]'],
    ['Linux', '', 'Linux'],
    ['Linux', 'x', 'Linu[x]'],
  ])('marks(%s, %s)', (name, q, want) => {
    expect(marks(name, q).map((m) => (m.hit ? `[${m.text}]` : m.text)).join('')).toBe(want)
  })
})

describe('treeMove', () => {
  const nodes = [node('A', [node('A / B', [node('A / B / C')])]), node('D')]
  const rows = treeShown(nodes, [], new Set(['c:a'])).rows // A open, B closed, D
  it.each([
    ['', 'ArrowDown', { focus: 'c:a' }],
    ['c:a', 'ArrowDown', { focus: 'c:a / b' }],
    ['c:d', 'ArrowDown', { focus: 'c:d' }],
    ['c:a / b', 'ArrowUp', { focus: 'c:a' }],
    ['c:a / b', 'Home', { focus: 'c:a' }],
    ['c:a', 'End', { focus: 'c:d' }],
    ['c:a / b', 'ArrowRight', { toggle: 'c:a / b', open: true }],
    ['c:a', 'ArrowRight', { focus: 'c:a / b' }],
    ['c:d', 'ArrowRight', null],
    ['c:a', 'ArrowLeft', { toggle: 'c:a', open: false }],
    ['c:a / b', 'ArrowLeft', { focus: 'c:a' }],
    ['c:d', 'ArrowLeft', null],
    ['c:a', 'x', null],
  ])('%s %s', (current, key, want) => {
    expect(treeMove(rows, current, key)).toEqual(want)
  })
  it('nothing to move in', () => expect(treeMove([], '', 'ArrowDown')).toBe(null))
})

describe('allPaths and mergeTargets', () => {
  it('lists every path and what a category can merge into', () => {
    const paths = allPaths([node('A', [node('A / B')]), node('C')])
    expect(paths).toEqual(['A', 'A / B', 'C'])
    expect(mergeTargets(paths, 'A')).toEqual(['C'])
    expect(mergeTargets(paths, 'A / B')).toEqual(['A', 'C'])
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
