import { describe, expect, it } from 'vitest'
import { crumbs, currentHeading, groupOf, groupRows, mergeLinks, outlineOf, parseFilter, readMinutes, shownTags, wordCount } from './itemview'

describe('parseFilter', () => {
  it.each([
    ['', { text: '', tag: '' }],
    ['neovim lua', { text: 'neovim lua', tag: '' }],
    ['#linux', { text: '', tag: 'linux' }],
    ['  lua   #dev/go  config ', { text: 'lua config', tag: 'dev/go' }],
    ['#a #b', { text: '', tag: 'b' }],
    ['# alone', { text: '# alone', tag: '' }],
  ])('%j', (s, want) => expect(parseFilter(s)).toEqual(want))
})

describe('groupOf and groupRows', () => {
  const now = new Date(2026, 11, 16, 12) // Wednesday
  it.each([
    [new Date(2026, 11, 14, 8), { kind: 'week' }],
    [new Date(2026, 11, 13, 23), { kind: 'month' }],
    [new Date(2026, 11, 1), { kind: 'month' }],
    [new Date(2026, 10, 30), { kind: 'month-of', month: 10 }],
    [new Date(2025, 11, 20), { kind: 'year', year: 2025 }],
  ])('%s', (d, want) => expect(groupOf(d, now)).toEqual(want))
  it('starts the week on the chosen day', () => {
    expect(groupOf(new Date(2026, 11, 13, 10), now, 'sunday')).toEqual({ kind: 'week' })
  })
  it('cuts runs in the list’s order', () => {
    const rows = ['2026-12-15', '2026-12-14', '2026-12-02', '2026-11-03', '2026-11-01', '2024-05-05'].map((d) => ({ d: d + 'T10:00:00' }))
    const g = groupRows(rows, (r) => r.d, now)
    expect(g.map((x) => [x.group?.kind, x.rows.length])).toEqual([
      ['week', 2],
      ['month', 1],
      ['month-of', 2],
      ['year', 1],
    ])
  })
  it('does not group a list sorted by title', () => {
    expect(groupRows([1, 2], null, now)).toEqual([{ group: null, rows: [1, 2] }])
    expect(groupRows([], null, now)).toEqual([])
  })
})

describe('shownTags', () => {
  it('shows three and counts the rest', () => {
    expect(shownTags(['a', 'b', 'c', 'd', 'e'])).toEqual({ shown: ['a', 'b', 'c'], more: 2 })
    expect(shownTags(null)).toEqual({ shown: [], more: 0 })
  })
})

describe('wordCount and readMinutes', () => {
  it('counts words, not code, links or markup', () => {
    const md = '# Neovim setup\n\nSee [the docs](https://neovim.io) and [[01ABC|Vim]].\n\n```lua\nlocal x = 1\n```\n\n![shot](a.png) It’s fast — https://x.y/z\n'
    expect(wordCount(md)).toBe(9) // Neovim setup See the docs and Vim It’s fast
  })
  it('reads at 230 words a minute', () => {
    expect(readMinutes(0)).toBe(0)
    expect(readMinutes(10)).toBe(1)
    expect(readMinutes(1240)).toBe(5)
  })
})

describe('outlineOf and currentHeading', () => {
  it('lists headings with ids, text without tags', () => {
    const html = '<h1 id="h-neovim">Neovim</h1><p>x</p><h2 id="h-a">Concepts &amp; <code>init.lua</code></h2><h3>No id</h3><h3 id="h-b">File structure</h3><h5 id="h-c">Deep</h5>'
    expect(outlineOf(html)).toEqual([
      { level: 1, id: 'h-neovim', text: 'Neovim' },
      { level: 2, id: 'h-a', text: 'Concepts & init.lua' },
      { level: 3, id: 'h-b', text: 'File structure' },
    ])
  })
  it('finds the heading being read', () => {
    expect(currentHeading([0, 300, 900], 10)).toBe(0)
    expect(currentHeading([40, 300, 900], 10)).toBe(0)
    expect(currentHeading([-500, -20, 900], 10)).toBe(1)
    expect(currentHeading([], 10)).toBe(-1)
  })
})

describe('mergeLinks', () => {
  const l = (ref: string, title: string, via = 'explicit') => ({ ref, id: ref, kind: 'note', title, via })
  it('lists each object once with its direction', () => {
    const got = mergeLinks([l('vim', 'Vim'), l('php', 'PHP', 'wikilink'), l('lua', 'Lua', 'wikilink')], [l('lua', 'Lua', 'wikilink'), l('fmt', 'Lua Formatter'), l('vim', 'Vim', 'wikilink')])
    expect(got.map((m) => [m.link.title, m.dir, m.removable])).toEqual([
      ['Lua', 'both', false],
      ['Vim', 'both', true],
      ['PHP', 'to', false],
      ['Lua Formatter', 'from', false],
    ])
  })
  it('keeps × when one of two outgoing links is the field’s', () => {
    expect(mergeLinks([l('a', 'A', 'wikilink'), l('a', 'A')], []).map((m) => m.removable)).toEqual([true])
  })
})

describe('crumbs', () => {
  it('splits a category into levels with their paths', () => {
    expect(crumbs('Software / Go')).toEqual([
      { label: 'Software', path: 'Software' },
      { label: 'Go', path: 'Software / Go' },
    ])
    expect(crumbs('')).toEqual([])
  })
})
