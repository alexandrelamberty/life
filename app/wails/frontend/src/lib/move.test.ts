import { describe, expect, it } from 'vitest'
import { dragged, kept, moveData, moveMessage, mods, none, readMove, select, selecting, type Selection } from './move'

const order = ['a', 'b', 'c', 'd', 'e']
const plain = { toggle: false, range: false }
const ctrl = { toggle: true, range: false }
const shift = { toggle: false, range: true }
const both = { toggle: true, range: true }

describe('select', () => {
  const cases: [string, Selection, string, typeof plain, Selection][] = [
    ['a plain click selects one', { ids: ['a', 'b'], anchor: 'a' }, 'c', plain, { ids: ['c'], anchor: 'c' }],
    ['ctrl adds', { ids: ['a'], anchor: 'a' }, 'c', ctrl, { ids: ['a', 'c'], anchor: 'c' }],
    ['ctrl removes', { ids: ['a', 'c'], anchor: 'c' }, 'a', ctrl, { ids: ['c'], anchor: 'a' }],
    ['ctrl on nothing', none, 'b', ctrl, { ids: ['b'], anchor: 'b' }],
    ['shift selects a range down', { ids: ['b'], anchor: 'b' }, 'd', shift, { ids: ['b', 'c', 'd'], anchor: 'b' }],
    ['shift selects a range up', { ids: ['d'], anchor: 'd' }, 'b', shift, { ids: ['b', 'c', 'd'], anchor: 'd' }],
    ['shift replaces what was outside the range', { ids: ['a', 'e'], anchor: 'c' }, 'd', shift, { ids: ['c', 'd'], anchor: 'c' }],
    ['ctrl+shift adds the range', { ids: ['a', 'c'], anchor: 'c' }, 'e', both, { ids: ['a', 'c', 'd', 'e'], anchor: 'c' }],
    ['shift without an anchor toggles', none, 'c', shift, { ids: ['c'], anchor: 'c' }],
    ['shift from an anchor no longer shown toggles', { ids: ['x'], anchor: 'x' }, 'c', shift, { ids: ['x', 'c'], anchor: 'c' }],
  ]
  it.each(cases)('%s', (_, sel, id, m, want) => {
    expect(select(sel, id, order, m)).toEqual(want)
  })
})

describe('dragged', () => {
  it('drags the selection when the row is in it', () => {
    expect(dragged({ ids: ['a', 'c'], anchor: 'c' }, 'a')).toEqual(['a', 'c'])
  })
  it('drags the row alone otherwise', () => {
    expect(dragged({ ids: ['a', 'c'], anchor: 'c' }, 'b')).toEqual(['b'])
  })
})

describe('kept', () => {
  it('drops what is no longer shown', () => {
    expect(kept({ ids: ['a', 'x', 'c'], anchor: 'x' }, order)).toEqual({ ids: ['a', 'c'], anchor: '' })
  })
  it('keeps the same selection object when nothing went', () => {
    const s = { ids: ['a'], anchor: 'a' }
    expect(kept(s, order)).toBe(s)
  })
})

describe('drag data', () => {
  it('round-trips, without duplicates', () => {
    expect(readMove(moveData('task', ['a', 'b', 'a']), 'task')).toEqual({ kind: 'task', ids: ['a', 'b'] })
  })
  it.each([[''], ['text'], ['{}'], ['null'], ['{"kind":"task","ids":[]}'], ['{"kind":"task","ids":[1,""]}'], ['{"kind":"event","ids":["a"]}']])(
    'ignores %s for tasks',
    (d) => {
      expect(readMove(d, 'task')).toBeNull()
    },
  )
})

describe('mods', () => {
  it('reads Ctrl, ⌘ and Shift', () => {
    expect(mods({ ctrlKey: false, metaKey: true, shiftKey: false })).toEqual(ctrl)
    expect(selecting(mods({ ctrlKey: false, metaKey: false, shiftKey: true }))).toBe(true)
    expect(selecting(mods({ ctrlKey: false, metaKey: false, shiftKey: false }))).toBe(false)
  })
})

describe('moveMessage', () => {
  it.each([
    [2, 2, 'Moved 2 to Work'],
    [1, 1, 'Moved 1 to Work'],
    [1, 3, 'Moved 1 to Work (2 already there)'],
    [0, 1, 'Already in Work'],
    [0, 4, 'All already in Work'],
  ])('%i of %i', (n, asked, want) => {
    expect(moveMessage(n, asked, 'Work')).toBe(want)
  })
})
