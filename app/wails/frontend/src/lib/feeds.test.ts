import { describe, expect, it } from 'vitest'
import {
  age,
  dayGroups,
  errorCode,
  failingDays,
  feedsHref,
  feedsPlace,
  feedRows,
  groupFeeds,
  healthOf,
  manageHref,
  paywalled,
  perWeek,
  phonePane,
  playerName,
  plays,
  progress,
  readerShown,
  rowTime,
  sortFeedRows,
  sparkline,
  step,
  youTubeID,
} from './feeds'

const f = (id: string, category: string, unread = 1, archived = false, muted = false) => ({ id, title: id, category, unread, archived, muted })

describe('groupFeeds', () => {
  it('groups by folder, empty folders kept, feeds without one last, archived ones out, muted ones not counted', () => {
    const gs = groupFeeds(
      [f('a', 'Dev'), f('b', 'dev', 2), f('c', ''), f('d', 'News / World', 3), f('e', 'News', 1, true), f('m', 'Dev', 5, false, true)],
      ['Fun', 'dev', ''],
    )
    expect(gs.map((g) => [g.category, g.feeds.map((x) => x.id), g.unread])).toEqual([
      ['Dev', ['a', 'b', 'm'], 3],
      ['Fun', [], 0],
      ['News / World', ['d'], 3],
      ['', ['c'], 1],
    ])
  })
})

describe('feedRows', () => {
  const gs = groupFeeds([f('a', 'News'), f('b', 'Dev / Go', 2), f('c', ''), f('d', 'dev / Go / Web', 3), f('m', 'News', 5, false, true)], ['Fun'])
  const show = (folded: string[]) => feedRows(gs, (p) => folded.includes(p), 'None').map((r) => `${'.'.repeat(r.depth)}${r.feed ? '-' : ''}${r.name} ${r.unread}${r.parent ? (r.open ? ' v' : ' >') : ''}`)
  it('nests the folders, levels without feeds too, unread with those below, No folder last', () =>
    expect(show([])).toEqual(['Dev 5 v', '.Go 5 v', '..Web 3 v', '...-d 3', '..-b 2', 'Fun 0', 'News 1 v', '.-a 1', '.-m 0', 'None 1 v', '.-c 1']))
  it('a folded one keeps its count', () => expect(show(['Dev', 'News', ''])).toEqual(['Dev 5 >', 'Fun 0', 'News 1 >', 'None 1 >']))
  it('a feed knows its folder, keys are unique', () => {
    const rows = feedRows(gs, () => false, 'None')
    expect(rows.find((r) => r.feed?.id === 'd')?.path.toLowerCase()).toBe('dev / go / web')
    expect(new Set(rows.map((r) => r.key)).size).toBe(rows.length)
  })
})

describe('places', () => {
  it('reads and writes the address', () => {
    expect(feedsPlace({})).toEqual({ feed: '', category: '', view: '', state: 'unread', sort: 'newest', q: '', entry: '' })
    expect(feedsPlace({ feed: 'F', category: 'x', view: 'today', show: 'starred', entry: 'E', sort: 'oldest', q: 'go' })).toEqual({
      feed: 'F',
      category: '',
      view: '',
      state: 'starred',
      sort: 'oldest',
      q: 'go',
      entry: 'E',
    })
    expect(feedsPlace({ view: 'later' }).view).toBe('later')
    expect(feedsPlace({ view: 'inbox', show: 'bogus', sort: 'x' })).toMatchObject({ view: '', state: 'unread', sort: 'newest' })
    expect(feedsHref({})).toBe('#/feeds')
    expect(feedsHref({ state: 'unread', sort: 'newest' })).toBe('#/feeds?show=unread')
    expect(feedsHref({ category: 'News / World', state: 'all', entry: 'E' })).toBe('#/feeds?category=News+%2F+World&show=all&entry=E')
    expect(feedsHref({ feed: 'F', category: 'x', view: 'today', state: 'unread', sort: 'newest' })).toBe('#/feeds?feed=F')
    expect(feedsHref({ view: 'today', sort: 'oldest', q: 'a b' })).toBe('#/feeds?view=today&sort=oldest&q=a+b')
    expect(manageHref()).toBe('#/feeds/manage')
    expect(manageHref({ add: '', feed: 'F' })).toBe('#/feeds/manage?add=&feed=F')
    expect(manageHref({ replace: 'R' })).toBe('#/feeds/manage?replace=R')
  })
  it('picks the phone pane', () => {
    expect(phonePane({})).toBe('feeds')
    expect(phonePane({ show: 'all' })).toBe('entries')
    expect(phonePane({ show: 'unread' })).toBe('entries')
    expect(phonePane({ feed: 'F', entry: 'E' })).toBe('entry')
    expect(phonePane({ feed: 'F' }, true)).toBe('manage')
  })
})

describe('days', () => {
  const now = new Date(2026, 11, 18, 12, 0)
  const at = (d: Date) => ({ published: d.toISOString() })
  it('groups the list by local day, in its order', () => {
    const rows = [at(new Date(2026, 11, 18, 3, 40)), at(new Date(2026, 11, 18, 0, 0)), at(new Date(2026, 11, 17, 23, 59)), at(new Date(2026, 11, 14, 9)), at(new Date(2025, 0, 2, 9))]
    const gs = dayGroups(rows, now, 'en', { today: 'Today', yesterday: 'Yesterday' })
    expect(gs.map((g) => [g.key, g.rows.length])).toEqual([
      ['2026-12-18', 2],
      ['2026-12-17', 1],
      ['2026-12-14', 1],
      ['2025-01-02', 1],
    ])
    expect(gs[0].label).toBe('Today')
    expect(gs[1].label).toBe('Yesterday')
    expect(gs[2].label).toMatch(/Monday/)
    expect(gs[3].label).toMatch(/2025/)
    expect(new Date(gs[0].since).getTime()).toBe(new Date(2026, 11, 18).getTime())
    expect(new Date(gs[0].until).getTime()).toBe(new Date(2026, 11, 19).getTime())
  })
  it('gives a row its time', () => {
    expect(rowTime(new Date(2026, 11, 18, 3, 40).toISOString(), now, 'en-GB')).toBe('03:40')
    expect(rowTime(new Date(2026, 11, 17, 22, 5).toISOString(), now, 'en-GB')).toBe('22:05')
    expect(rowTime(new Date(2026, 11, 14, 9).toISOString(), now, 'en-GB')).toBe('Mon')
    expect(rowTime(new Date(2026, 10, 2, 9).toISOString(), now, 'en-GB')).toMatch(/Nov/)
  })
  it('spots paywalls and reading progress', () => {
    expect(paywalled('[$] The trouble with FUSE')).toBe(true)
    expect(paywalled('Costs $5 [$]')).toBe(false)
    expect(progress(0, 1000, 500)).toBe(0)
    expect(progress(250, 1000, 500)).toBe(0.5)
    expect(progress(900, 1000, 500)).toBe(1)
    expect(progress(0, 500, 500)).toBe(1)
  })
})

describe('manage', () => {
  const now = new Date('2026-12-18T12:00:00Z')
  it('sums up how often and draws it', () => {
    expect(perWeek([])).toBe(0)
    expect(perWeek([1, 2, 3, 4])).toBe(2.5)
    expect(perWeek([10, 20])).toBe(15)
    expect(sparkline([], 50, 10)).toBe('')
    expect(sparkline([0, 2, 1], 52, 12)).toBe('1,11 26,1 51,6')
    expect(sparkline([0, 0], 52, 12)).toBe('1,11 51,11')
  })
  it('sorts feeds by health', () => {
    const day = (d: number) => new Date(now.getTime() - d * 86400000).toISOString()
    expect(healthOf({ errors: 2, last: day(1) }, now)).toBe('failing')
    expect(healthOf({ gone: true }, now)).toBe('failing')
    expect(healthOf({ last: day(1) }, now)).toBe('ok')
    expect(healthOf({ last: day(61) }, now)).toBe('silent')
    expect(healthOf({}, now)).toBe('silent')
    expect(healthOf({ created: day(1) }, now)).toBe('new')
    expect(failingDays({ errors: 3, lastOK: day(21) }, now)).toBe(21)
    expect(failingDays({ errors: 3, created: day(2.5) }, now)).toBe(2)
    expect(failingDays({ errors: 3 }, now)).toBe(0)
    expect(errorCode('https://old.example/feed: 404 Not Found')).toBe('404')
    expect(errorCode('https://x.example:8404/feed: 503 Service Unavailable')).toBe('503')
    expect(errorCode('dial tcp: lookup old.example: no such host')).toBe('')
    expect(errorCode('read 1404 bytes')).toBe('')
  })
  it('sorts the table', () => {
    const r = (title: string, category: string, unread: number, rate: number, lastFetch: string) => ({ title, category, unread, rate, lastFetch })
    const rows = [r('b', '', 5, 1, '2026-12-18T10:00:00Z'), r('A', 'Dev', 5, 3, ''), r('c', 'Linux', 1, 2, '2026-12-18T11:00:00Z')]
    const titles = (col: Parameters<typeof sortFeedRows>[1], desc = false) => sortFeedRows(rows, col, desc).map((x) => x.title)
    expect(titles('title')).toEqual(['A', 'b', 'c'])
    expect(titles('title', true)).toEqual(['c', 'b', 'A'])
    expect(titles('folder')).toEqual(['A', 'c', 'b'])
    expect(titles('unread', true)).toEqual(['A', 'b', 'c'])
    expect(titles('rate')).toEqual(['b', 'c', 'A'])
    expect(titles('fetch')).toEqual(['b', 'c', 'A'])
  })
})

describe('age', () => {
  const now = new Date(2026, 11, 18, 12, 0)
  const l = { now: 'now', min: 'min', h: 'h' }
  const at = (d: Date) => age(d.toISOString(), now, 'en', l)
  it('is short', () => {
    expect(at(new Date(2026, 11, 18, 11, 59, 30))).toBe('now')
    expect(at(new Date(2026, 11, 18, 11, 15))).toBe('45 min')
    expect(at(new Date(2026, 11, 18, 2, 0))).toBe('10 h')
    expect(at(new Date(2026, 11, 15, 9, 0))).toMatch(/15/)
    expect(at(new Date(2026, 10, 2, 9, 0))).toMatch(/Nov/)
    expect(at(new Date(2025, 10, 2, 9, 0))).toMatch(/2025/)
  })
})

describe('step and youTubeID', () => {
  it('steps through the list', () => {
    expect(step(['a', 'b', 'c'], 'b', 1)).toBe('c')
    expect(step(['a', 'b', 'c'], 'a', -1)).toBe('')
    expect(step(['a', 'b'], 'x', 1)).toBe('a')
    expect(step([], '', 1)).toBe('')
  })
  it('finds videos', () => {
    expect(youTubeID('https://www.youtube.com/watch?v=abc123')).toBe('abc123')
    expect(youTubeID('https://youtu.be/xyz')).toBe('xyz')
    expect(youTubeID('https://youtube.com/shorts/s1')).toBe('s1')
    expect(youTubeID('https://example.org/watch?v=1')).toBe('')
    expect(youTubeID('nope')).toBe('')
  })
})

describe('player', () => {
  it('plays videos when the player is on', () => {
    expect(plays({ play: 'https://youtu.be/x' }, true)).toBe(true)
    expect(plays({ play: 'https://youtu.be/x' }, false)).toBe(false)
    expect(plays({ play: '' }, true)).toBe(false)
    expect(plays(null, true)).toBe(false)
  })
  it('names the player', () => {
    expect(playerName([], ['mpv'])).toBe('mpv')
    expect(playerName(['/usr/local/bin/vlc', '--fs'], ['mpv'])).toBe('vlc')
    expect(playerName(['C:\\Tools\\mpv.exe'], ['mpv'])).toBe('mpv')
    expect(playerName(undefined, undefined)).toBe('mpv')
  })
})

describe('readerShown', () => {
  it.each([
    ['reader', false, true],
    ['reader', true, true],
    ['cards', false, false],
    ['cards', true, true],
    ['list', false, false],
    ['list', true, true],
  ] as const)('%s, open %s: %s', (layout, open, want) => {
    expect(readerShown(layout, open)).toBe(want)
  })
})
