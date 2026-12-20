import { describe, expect, it } from 'vitest'
import type { CategoryNode, ItemSummary } from './api'
import { allPaths, dropTarget, itemsToMove, joinPath, levelOf, mergeTargets, openTo, parentOf, renamed, treeKey, treeMove, treeShown, under, type TreeRow } from './categorytree'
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
  const items = [item('bills', 'Home'), item('rake', 'Home / Garden'), item('saw', 'home / garden / tools'), item('memo', 'Work'), item('loose'), item('lost', 'Gone')]
  const show = (rows: TreeRow[]) =>
    rows.map((r) =>
      r.item ? `${'.'.repeat(r.depth)}-${r.item.id}` : `${'.'.repeat(r.depth)}${r.key === 'none' ? '(none)' : r.name} ${r.count}${r.open ? ' open' : ''}${r.parent ? ' >' : ''}`,
    )

  it('shows the top level closed, counts with the levels below, No category last', () => {
    const v = treeShown(nodes, items, new Set())
    expect(show(v.rows)).toEqual(['Drafts 0', 'Home 3 >', 'Work 1 >', '(none) 2 >'])
    expect([v.all, v.emptyCount]).toEqual([7, 3])
  })
  it('an open category shows its lower categories, then its items', () => {
    const v = treeShown(nodes, items, new Set(['c:home', 'c:home / garden', 'none']))
    expect(show(v.rows)).toEqual([
      'Drafts 0', 'Home 3 open >', '.Garden 2 open >', '..Tools 1 >', '..-rake', '.Old 0 >', '.-bills', 'Work 1 >',
      '(none) 2 open >', '.-loose', '.-lost',
    ])
    const rake = v.rows.find((r) => r.item?.id === 'rake')!
    expect([rake.key, rake.path]).toEqual(['i:rake', 'Home / Garden'])
  })
  it('a closed parent hides its open children', () => {
    expect(show(treeShown(nodes, items, new Set(['c:home / garden'])).rows)).toEqual(['Drafts 0', 'Home 3 >', 'Work 1 >', '(none) 2 >'])
  })
  it('hide empty folds the empties away, to be shown by their path', () => {
    const open = new Set(['c:home', 'c:home / old'])
    const v = treeShown(nodes, items, open, { hideEmpty: true })
    expect(show(v.rows)).toEqual(['Home 3 open >', '.Garden 2 >', '.-bills', 'Work 1 >', '(none) 2 >'])
    expect(v.empties).toEqual([])
    expect(v.emptyCount).toBe(3)
    const w = treeShown(nodes, items, open, { hideEmpty: true, showEmpties: true })
    expect(show(w.empties)).toEqual(['Drafts 0', 'Home / Old 0 open >', '.Box 0'])
  })
  it('a filtered list leaves the empties out with no fold, and expand opens what holds something', () => {
    const v = treeShown(nodes, [item('saw', 'Home / Garden / Tools')], new Set(), { filtered: true, showEmpties: true, expand: true })
    expect(show(v.rows)).toEqual(['Home 1 open >', '.Garden 1 open >', '..Tools 1 open >', '...-saw'])
    expect(v.empties).toEqual([])
  })
  it('no items, no No category', () => {
    expect(show(treeShown([node('Work')], [], new Set()).rows)).toEqual(['Work 0'])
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

describe('itemsToMove', () => {
  const items = [item('a', 'Home'), item('b', 'Work'), item('c'), item('lost', 'Gone')]
  it.each([
    ['one item', 'a', [], 'Work', ['a']],
    ['where it is already, case ignored', 'a', [], 'HOME', []],
    ['the selection it is in', 'a', ['a', 'b', 'c'], 'Work', ['a', 'c']],
    ['not the selection it is not in', 'c', ['a', 'b'], 'Work', ['c']],
    ['out of its category', 'a', [], '', ['a']],
    ['none to none', 'c', [], '', []],
    ['a category the tree lacks, to none', 'lost', [], '', ['lost']],
  ])('%s', (_, dragged, picked, onto, want) => {
    expect(itemsToMove(items, dragged, picked, onto)).toEqual(want)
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
