import { describe, expect, it } from 'vitest'
import { groupRejected } from './rejected'

describe('groupRejected', () => {
  it('groups by entity and error, largest first', () => {
    const type = 'invalid: item: type: unknown item type "bookmark"'
    const g = groupRejected([
      { entity: 'item', id: 'n1', error: 'invalid: body: too long' },
      { entity: 'item', id: 'b1', error: type },
      { entity: 'item', id: 'b2', error: type },
      { entity: 'collection', id: 'c1', error: type },
    ])
    expect(g.map((x) => [x.entity, x.ids])).toEqual([
      ['item', ['b1', 'b2']],
      ['item', ['n1']],
      ['collection', ['c1']],
    ])
    expect(g[0].error).toBe(type)
  })
  it('takes nothing', () => {
    expect(groupRejected(null)).toEqual([])
    expect(groupRejected([])).toEqual([])
  })
})
