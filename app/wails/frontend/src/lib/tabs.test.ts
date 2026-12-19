import { describe, expect, it } from 'vitest'
import { tabFor } from './tabs'

describe('tabFor', () => {
  it.each([
    ['today', '', 'today'],
    ['shopping', '', 'today'],
    ['items', '', 'items'],
    ['item', '', 'items'],
    ['calendar', '', 'calendar'],
    ['event', '', 'calendar'],
    ['tasks', '', 'tasks'],
    ['task', '', 'tasks'],
    ['journal', '', 'more'],
    ['entry', '', 'more'],
    ['contacts', '', 'more'],
    ['conflicts', '', 'more'],
    ['settings', '', 'more'],
    ['edit', '#/items/note?id=01X', 'items'],
    ['edit', '#/task/01X', 'tasks'],
    ['edit', '#/event/01X', 'calendar'],
    ['edit', '#/contacts/01X', 'more'],
    ['edit', '', 'items'],
    ['edit', '#/edit/01Y', 'items'],
  ])('%s from %s → %s', (name, from, want) => {
    expect(tabFor(name, from)).toBe(want)
  })
})
