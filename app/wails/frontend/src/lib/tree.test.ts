import { describe, expect, it } from 'vitest'
import { keepRows, keepSame, treeMove, type TreeRow } from './tree'

const row = (key: string, depth = 0, parent = false, open = false): TreeRow => ({ key, name: key, depth, parent, open })

describe('treeMove', () => {
  // a open over b (closed), a line of text, then d.
  const rows = [row('a', 0, true, true), row('b', 1, true), { ...row('n', 1), note: true }, row('d')]
  it.each([
    ['', 'ArrowDown', { focus: 'a' }],
    ['a', 'ArrowDown', { focus: 'b' }],
    ['b', 'ArrowDown', { focus: 'd' }],
    ['d', 'ArrowDown', { focus: 'd' }],
    ['d', 'ArrowUp', { focus: 'b' }],
    ['b', 'Home', { focus: 'a' }],
    ['a', 'End', { focus: 'd' }],
    ['b', 'ArrowRight', { toggle: 'b', open: true }],
    ['a', 'ArrowRight', { focus: 'b' }],
    ['d', 'ArrowRight', null],
    ['a', 'ArrowLeft', { toggle: 'a', open: false }],
    ['b', 'ArrowLeft', { focus: 'a' }],
    ['d', 'ArrowLeft', null],
    ['a', 'x', null],
  ])('%s %s', (current, key, want) => expect(treeMove(rows, current, key)).toEqual(want))
  it('nothing to move in', () => expect(treeMove([], '', 'ArrowDown')).toBe(null))
})

describe('keepRows', () => {
  it('keeps the rows that did not change, and only those', () => {
    const old = [row('a', 0, true, true), row('b', 1), row('c', 1)]
    const next = [row('a', 0, true, false), row('c', 1), row('d')]
    const got = keepRows(new Map(old.map((r) => [r.key, r])), next)
    expect(got).toEqual(next)
    expect(got.map((r) => old.includes(r))).toEqual([false, true, false])
  })
  it('a field more or less is a change', () => {
    const o = row('a')
    expect(keepRows(new Map([['a', o]]), [{ ...o, note: true }])[0]).not.toBe(o)
    expect(keepRows(new Map([['a', { ...o, note: true }]]), [o])[0]).toBe(o)
  })
})

describe('keepSame', () => {
  it('keeps the entries of the same content', () => {
    const a = { id: 'a', n: 1 }
    const got = keepSame([a, { id: 'b', n: 1 }], [{ id: 'b', n: 2 }, { id: 'a', n: 1 }, { id: 'c', n: 1 }])
    expect(got).toEqual([{ id: 'b', n: 2 }, { id: 'a', n: 1 }, { id: 'c', n: 1 }])
    expect(got[1]).toBe(a)
  })
})
