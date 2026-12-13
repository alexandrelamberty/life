import { describe, expect, it } from 'vitest'
import { defaultOrder, isSort, orderOf, parseStored, sorts, storageKey } from './listsort'

describe('sorts', () => {
  it('match store.ItemSorts, default first', () => {
    expect(sorts.map(([v]) => v)).toEqual(['updated', 'updated-asc', 'created', 'created-asc', 'title', 'title-desc'])
    expect(defaultOrder.sort).toBe('updated')
  })
  it('isSort', () => {
    expect(isSort('title-desc')).toBe(true)
    expect(isSort('size')).toBe(false)
    expect(isSort('')).toBe(false)
  })
})

describe('storageKey', () => {
  it('per type, All items apart', () => {
    expect(storageKey('note')).toBe('life.list.note.order')
    expect(storageKey('')).toBe('life.list.all.order')
  })
})

describe('parseStored', () => {
  const cases: [string | null, ReturnType<typeof parseStored>][] = [
    [null, defaultOrder],
    ['', defaultOrder],
    ['not json', defaultOrder],
    ['42', defaultOrder],
    ['{"sort":"title","pinnedFirst":true}', { sort: 'title', pinnedFirst: true }],
    ['{"sort":"size","pinnedFirst":"yes"}', defaultOrder],
    ['{"sort":"created-asc"}', { sort: 'created-asc', pinnedFirst: false }],
  ]
  for (const [raw, want] of cases) it(String(raw), () => expect(parseStored(raw)).toEqual(want))
})

describe('orderOf', () => {
  const stored = { sort: 'title', pinnedFirst: true } as const
  const cases: [string, Record<string, string>, ReturnType<typeof orderOf>][] = [
    ['the stored order when the address has none', {}, stored],
    ['the address wins', { sort: 'created' }, { sort: 'created', pinnedFirst: true }],
    ['an unknown sort in the address is ignored', { sort: 'size' }, stored],
    ['pinned=off', { pinned: 'off' }, { sort: 'title', pinnedFirst: false }],
    ['pinned=top', { pinned: 'top' }, stored],
  ]
  for (const [name, q, want] of cases) it(name, () => expect(orderOf(q, stored)).toEqual(want))
  it('pinned=top over a stored off', () => expect(orderOf({ pinned: 'top' }, defaultOrder).pinnedFirst).toBe(true))
})
