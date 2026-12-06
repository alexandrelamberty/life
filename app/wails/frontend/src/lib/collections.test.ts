import { describe, expect, it } from 'vitest'
import { chooseOf, holdingText, kindOf, lockedHolds, purposeLabel } from './collections'

describe('chooseOf', () => {
  it('reads the cause of a choose error', () => {
    const e = Object.assign(new Error('Which calendar for tasks?'), {
      cause: { code: 'choose_collection', purpose: 'task', message: 'm', candidates: [{ id: '1', slug: 'a', name: 'A' }] },
    })
    expect(chooseOf(e)?.purpose).toBe('task')
    expect(chooseOf(e)?.candidates).toHaveLength(1)
  })
  it.each([[new Error('x')], [null], ['text'], [{ cause: { code: 'other' } }]])('ignores %s', (e) => {
    expect(chooseOf(e)).toBeNull()
  })
  it('tolerates missing candidates', () => {
    expect(chooseOf({ cause: { code: 'choose_collection', purpose: 'event' } })?.candidates).toEqual([])
  })
})

describe('labels', () => {
  it.each([
    ['notebook', 'items', 'notebook'],
    ['task', 'tasks', 'calendar'],
    ['journal', 'journal entries', 'calendar'],
    ['contact', 'contacts', 'addressbook'],
  ])('%s', (p, label, kind) => {
    expect(purposeLabel(p)).toBe(label)
    expect(kindOf(p)).toBe(kind)
  })
})

describe('holding', () => {
  const h = [
    { purpose: 'event', takes: true, count: 3 },
    { purpose: 'task', takes: true, count: 1 },
    { purpose: 'journal', takes: false, count: 1 },
  ]
  it('describes it', () => {
    expect(holdingText(h)).toBe('3 events, 1 task, 1 journal entry (no new ones)')
  })
  it('locks kinds with live objects', () => {
    expect(lockedHolds(h)).toEqual(['event', 'task'])
    expect(lockedHolds([{ purpose: 'task', takes: true, count: 0 }])).toEqual([])
  })
})
