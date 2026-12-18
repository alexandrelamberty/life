import { describe, expect, it } from 'vitest'
import { age, feedsHref, feedsPlace, groupFeeds, phonePane, step, youTubeID } from './feeds'

const f = (id: string, category: string, unread = 1, archived = false) => ({ id, title: id, category, unread, archived })

describe('groupFeeds', () => {
  it('groups by category, feeds without one first, archived ones out', () => {
    const gs = groupFeeds([f('a', 'Dev'), f('b', 'dev', 2), f('c', ''), f('d', 'News / World', 3), f('e', 'News', 1, true)])
    expect(gs.map((g) => [g.category, g.feeds.map((x) => x.id), g.unread])).toEqual([
      ['', ['c'], 1],
      ['Dev', ['a', 'b'], 3],
      ['News / World', ['d'], 3],
    ])
  })
})

describe('places', () => {
  it('reads and writes the address', () => {
    expect(feedsPlace({})).toEqual({ feed: '', category: '', state: 'unread', entry: '' })
    expect(feedsPlace({ feed: 'F', category: 'x', show: 'starred', entry: 'E' })).toEqual({ feed: 'F', category: '', state: 'starred', entry: 'E' })
    expect(feedsPlace({ show: 'bogus' }).state).toBe('unread')
    expect(feedsHref({})).toBe('#/feeds')
    expect(feedsHref({ category: 'News / World', state: 'all', entry: 'E' })).toBe('#/feeds?category=News+%2F+World&show=all&entry=E')
    expect(feedsHref({ feed: 'F', category: 'x', state: 'unread' })).toBe('#/feeds?feed=F')
  })
  it('picks the phone pane', () => {
    expect(phonePane({})).toBe('feeds')
    expect(phonePane({ show: 'all' })).toBe('entries')
    expect(phonePane({ feed: 'F', entry: 'E' })).toBe('entry')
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
