// The Feeds screen (decision 0117): which feeds, entries and pane to show.

/** The part of a feed the menu of feeds needs (feeds.Subscription). */
export interface FeedLike {
  id: string
  title: string
  category: string
  archived: boolean
  unread: number
}

/** A category of the menu with its feeds and their unread entries. */
export interface FeedGroup<F extends FeedLike> {
  category: string // "" = the feeds without one, shown first without a heading
  feeds: F[]
  unread: number
}

/** groupFeeds puts the feeds (not archived ones) under their categories, in the order given (by category, then title). */
export function groupFeeds<F extends FeedLike>(feeds: F[]): FeedGroup<F>[] {
  const out: FeedGroup<F>[] = []
  for (const f of feeds) {
    if (f.archived) continue
    let g = out.find((x) => x.category.toLowerCase() === f.category.toLowerCase())
    if (!g) {
      g = { category: f.category, feeds: [], unread: 0 }
      out.push(g)
    }
    g.feeds.push(f)
    g.unread += f.unread
  }
  return out.sort((a, b) => (a.category === '' ? -1 : b.category === '' ? 1 : 0))
}

export type EntryState = 'unread' | 'all' | 'starred'

/** What the screen shows, from the address: #/feeds?feed=…|category=…&show=…&entry=… */
export interface FeedsPlace {
  feed: string
  category: string
  state: EntryState
  entry: string
}

export function feedsPlace(q: Record<string, string>): FeedsPlace {
  const state = q.show === 'all' || q.show === 'starred' ? q.show : 'unread'
  return { feed: q.feed ?? '', category: q.feed ? '' : (q.category ?? ''), state, entry: q.entry ?? '' }
}

/** feedsHref is the address of a place; unread and empty parts are left out. */
export function feedsHref(p: Partial<FeedsPlace>): string {
  const q = new URLSearchParams()
  if (p.feed) q.set('feed', p.feed)
  else if (p.category) q.set('category', p.category)
  if (p.state && p.state !== 'unread') q.set('show', p.state)
  if (p.entry) q.set('entry', p.entry)
  const s = q.toString()
  return '#/feeds' + (s ? '?' + s : '')
}

/**
 * phonePane is the one pane the phone shows: the entry when one is open, the
 * entries when a feed, a category or a view was picked (the address has a
 * query), else the menu of feeds.
 */
export function phonePane(q: Record<string, string>): 'feeds' | 'entries' | 'entry' {
  if (q.entry) return 'entry'
  return Object.keys(q).length ? 'entries' : 'feeds'
}

/**
 * age is how long ago an entry was published, short: "now", "5 min", "3 h",
 * then the day ("Mon 14"), then the date with the year when it is not this
 * year's.
 */
export function age(published: string, now: Date, locale: string, labels: { now: string; min: string; h: string }): string {
  const d = new Date(published)
  const s = (now.getTime() - d.getTime()) / 1000
  if (s < 60) return labels.now
  if (s < 3600) return `${Math.floor(s / 60)} ${labels.min}`
  if (s < 86400) return `${Math.floor(s / 3600)} ${labels.h}`
  if (s < 6 * 86400) return d.toLocaleDateString(locale, { weekday: 'short', day: 'numeric' })
  if (d.getFullYear() === now.getFullYear()) return d.toLocaleDateString(locale, { day: 'numeric', month: 'short' })
  return d.toLocaleDateString(locale, { day: 'numeric', month: 'short', year: 'numeric' })
}

/** step is the id dir (+1 next, −1 previous) from id in ids; the first when id is not there, "" past the ends. */
export function step(ids: string[], id: string, dir: 1 | -1): string {
  const i = ids.indexOf(id)
  if (i < 0) return ids[0] ?? ''
  return ids[i + dir] ?? ''
}

/** youTubeID is the video of a YouTube watch address, for its thumbnail as a link; "" otherwise. */
export function youTubeID(url: string): string {
  try {
    const u = new URL(url)
    const host = u.hostname.replace(/^(www\.|m\.)/, '')
    if (host === 'youtube.com' && u.pathname === '/watch') return u.searchParams.get('v') ?? ''
    if (host === 'youtube.com' && u.pathname.startsWith('/shorts/')) return u.pathname.slice(8)
    if (host === 'youtu.be') return u.pathname.slice(1)
  } catch {
    // not a URL
  }
  return ''
}
