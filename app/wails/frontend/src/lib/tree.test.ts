import { describe, expect, it } from 'vitest'
import { treeMove, type TreeRow } from './tree'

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
