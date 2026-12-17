import { describe, expect, it } from 'vitest'
import { allLists, openTab } from './shopping'

describe('openTab', () => {
  const lists = [{ slug: 'groceries' }, { slug: 'diy' }]
  const one = [{ slug: 'groceries' }]
  const cases: [string, { slug: string }[], string | null, string][] = [
    ['the list last picked', lists, 'diy', 'diy'],
    ['all lists, last picked', lists, allLists, allLists],
    ['all lists when none was picked', lists, null, allLists],
    ['all lists when the last is gone', lists, 'pharmacy', allLists],
    ['the only list', one, null, 'groceries'],
    ['the only list, even after all lists', one, allLists, 'groceries'],
    ['none without lists', [], 'diy', ''],
  ]
  for (const [name, ls, last, want] of cases) it(name, () => expect(openTab(ls, last)).toBe(want))
})
