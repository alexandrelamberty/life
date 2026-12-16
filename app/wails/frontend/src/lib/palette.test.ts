import { describe, expect, it } from 'vitest'
import { appEntries, fuzzy, parseQuery, rank, score, target, used } from './palette'

describe('fuzzy', () => {
  it.each([
    ['nn', 'New note', true],
    ['cal w', 'Calendar: week', true],
    ['', 'anything', true],
    ['NOTE', 'New note', true],
    ['ete', 'Été', true],
    ['xyz', 'New note', false],
    ['nnn', 'New note', false],
    ['wk', 'Calendar: week', true],
  ])('%j in %j: %s', (q, t, match) => {
    expect(fuzzy(q, t) > 0).toBe(match)
  })
  it('scores word starts above letters inside words', () => {
    expect(fuzzy('nn', 'New note')).toBeGreaterThan(fuzzy('nn', 'Connection'))
  })
  it('scores a substring above scattered letters', () => {
    expect(fuzzy('sync', 'Sync now')).toBeGreaterThan(fuzzy('sync', 'Settings: you can'))
  })
  it('prefers the word start of a later letter', () => {
    // "tw" should take the T of "Tasks" and the W of "week", not the w in "new".
    expect(fuzzy('nw', 'New week')).toBeGreaterThan(fuzzy('nw', 'Newly'))
  })
})

const cmds = [
  { id: 'go.today', title: 'Today', group: 'Go to' },
  { id: 'new.note', title: 'Note', group: 'New', keywords: 'create write' },
  { id: 'go.notes', title: 'Notes', group: 'Go to' },
  { id: 'sync.now', title: 'Sync now', group: 'Sync' },
]
const ids = (q: string, recent: string[] = []) => rank(cmds, q, recent).map((c) => c.id)

describe('rank', () => {
  it('lists all with an empty query, recent first', () => {
    expect(ids('')).toEqual(['go.today', 'new.note', 'go.notes', 'sync.now'])
    expect(ids('', ['sync.now', 'go.notes'])).toEqual(['sync.now', 'go.notes', 'go.today', 'new.note'])
  })
  it('keeps matches only, best first', () => {
    expect(ids('sync')).toEqual(['sync.now'])
    expect(ids('new note')[0]).toBe('new.note')
    expect(ids('notes')[0]).toBe('go.notes')
  })
  it('matches the group with the title', () => {
    expect(ids('go tod')).toEqual(['go.today'])
  })
  it('leaves out letters scattered over a long name', () => {
    const more = [...cmds, { id: 'sync.full', title: 'Full sync', group: 'Sync', keywords: 'snapshot resync' }, { id: 'win.capture', title: 'Quick capture', group: 'Window' }]
    expect(rank(more, 'note', []).map((c) => c.id).sort()).toEqual(['go.notes', 'new.note'])
    expect(rank(more, 'nn', []).map((c) => c.id)[0]).toBe('new.note')
    expect(rank(more, 'cal w', [])).toEqual([])
  })
  it('matches keywords', () => {
    expect(ids('create')).toEqual(['new.note'])
  })
  it('breaks ties by recent use, then by order', () => {
    const twins = [
      { id: 'a', title: 'Alpha', group: 'X' },
      { id: 'b', title: 'Alpha', group: 'X' },
    ]
    expect(score('alp', twins[0])).toBe(score('alp', twins[1]))
    expect(rank(twins, 'alp', []).map((c) => c.id)).toEqual(['a', 'b'])
    expect(rank(twins, 'alp', ['b']).map((c) => c.id)).toEqual(['b', 'a'])
  })
})

describe('used', () => {
  it('moves the id first and keeps max', () => {
    expect(used(['a', 'b', 'c'], 'b')).toEqual(['b', 'a', 'c'])
    expect(used(['a', 'b'], 'c', 2)).toEqual(['c', 'a'])
    expect(used([], 'a')).toEqual(['a'])
  })
})

describe('parseQuery', () => {
  it.each([
    ['', false, ''],
    ['note', false, 'note'],
    ['>', true, ''],
    ['> new', true, 'new'],
    ['  >sync', true, 'sync'],
    ['type:note >', false, 'type:note >'],
  ])('%j', (t, only, q) => {
    expect(parseQuery(t)).toEqual({ commandsOnly: only, query: q })
  })
})

describe('target', () => {
  const base = { quick: false, desktop: true, item: true, prefer: 'here', shift: false, ctrl: false }
  const cases: [string, Partial<typeof base>, string][] = [
    ['main window: an item here by default', {}, 'here'],
    ['main window: Shift opens the viewer', { shift: true }, 'viewer'],
    ['main window: viewer preferred', { prefer: 'viewer' }, 'viewer'],
    ['main window: viewer preferred, Shift here', { prefer: 'viewer', shift: true }, 'here'],
    ['main window: an unknown preference is here', { prefer: 'window' }, 'here'],
    ['main window: not an item, always here', { item: false, prefer: 'viewer', shift: true }, 'here'],
    ['phone: always here', { desktop: false, prefer: 'viewer', shift: true }, 'here'],
    ['palette window: an item in the viewer', { quick: true }, 'viewer'],
    ['palette window: Ctrl in Life', { quick: true, ctrl: true }, 'main'],
    ['palette window: the preference does not apply', { quick: true, prefer: 'here', shift: true }, 'viewer'],
    ['palette window: not an item, in Life', { quick: true, item: false }, 'main'],
  ]
  for (const [name, over, want] of cases) it(name, () => expect(target({ ...base, ...over })).toBe(want))
})

describe('appEntries', () => {
  const apps = appEntries([
    { id: 'org.mozilla.firefox.desktop', name: 'Firefox', generic_name: 'Web Browser', keywords: ['internet', 'www'] },
    { id: 'org.gnome.Nautilus.desktop', name: 'Files', comment: 'Access and organize files' },
    { id: 'foot.desktop', name: 'Foot', keywords: null },
  ])
  const found = (q: string, recent: string[] = []) => rank(apps, q, recent).map((a) => a.app.name)
  it('finds an application by name first', () => {
    expect(found('fi').sort()).toEqual(['Files', 'Firefox'])
    expect(found('fire')).toEqual(['Firefox'])
  })
  it('finds it by generic name or keywords, not by comment', () => {
    expect(found('browser')).toEqual(['Firefox'])
    expect(found('www')).toEqual(['Firefox'])
    expect(found('organize')).toEqual([])
  })
  it('puts the recently opened first among equals', () => {
    expect(found('f', ['app:foot.desktop'])[0]).toBe('Foot')
  })
  it('groups them as App', () => {
    expect(apps[2]).toMatchObject({ id: 'app:foot.desktop', group: 'App', keywords: '' })
  })
})
