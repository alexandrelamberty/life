import { describe, expect, it } from 'vitest'
import { openTab } from './shopping'

describe('openTab', () => {
  const lists = [{ slug: 'groceries' }, { slug: 'diy' }]
  const cases: [string, { slug: string }[], string | null, string][] = [
    ['the one last opened', lists, 'diy', 'diy'],
    ['the first when none was', lists, null, 'groceries'],
    ['the first when the last is gone', lists, 'pharmacy', 'groceries'],
    ['none without lists', [], 'diy', ''],
  ]
  for (const [name, ls, last, want] of cases) it(name, () => expect(openTab(ls, last)).toBe(want))
})
