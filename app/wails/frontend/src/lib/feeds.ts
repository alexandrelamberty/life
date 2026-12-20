// The Feeds screen (decisions 0117, 0118): which feeds, entries and pane to
// show, the entries by day, and the figures of Manage feeds.

import { joinPath, levelOf, parentOf, treeKey } from './categorytree'
import type { TreeRow } from './tree'

/** The part of a feed the menu of feeds needs (feeds.Subscription). */
export interface FeedLike {
  id: string
  title: string
  category: string
  archived: boolean
  unread: number
  muted?: boolean
}

/** A folder (a category) of the menu with its feeds and their unread entries; muted feeds do not count. */
export interface FeedGroup<F extends FeedLike> {
  category: string // "" = the feeds without one
  feeds: F[]
  unread: number
}

/**
 * groupFeeds puts the feeds (not archived ones) in their folders, in the
 * order given (by category, then title), with the empty folders named in
 * empty (made on this device, decision 0081). The feeds without a folder
 * come last; there is no such group when every feed has one.
 */
export function groupFeeds<F extends FeedLike>(feeds: F[], empty: string[] = []): FeedGroup<F>[] {
  const out: FeedGroup<F>[] = []
  const find = (c: string) => out.find((x) => x.category.toLowerCase() === c.toLowerCase())
  for (const f of feeds) {
    if (f.archived) continue
    let g = find(f.category)
    if (!g) {
      g = { category: f.category, feeds: [], unread: 0 }
      out.push(g)
    }
    g.feeds.push(f)
    if (!f.muted) g.unread += f.unread
  }
  for (const c of empty) if (c && !find(c)) out.push({ category: c, feeds: [], unread: 0 })
  return out.sort((a, b) =>
    a.category === '' ? 1 : b.category === '' ? -1 : a.category.toLowerCase().localeCompare(b.category.toLowerCase()),
  )
}

/** A row of the Feeds tree: a folder, a feed in it, or No folder. */
export interface FeedRow<F> extends TreeRow {
  path: string // the folder's; a feed's: its folder ('' for none)
  unread: number // a folder's: in it and below
  feed?: F
}

/**
 * feedRows nests the folders by their levels (decision 0131): each with the
 * folders below it, then its feeds; a level no feed is in directly shows
 * too. No folder comes last, named none. folded says which folders are closed.
 */
export function feedRows<F extends FeedLike>(groups: FeedGroup<F>[], folded: (path: string) => boolean, none: string): FeedRow<F>[] {
  interface Node {
    path: string
    feeds: F[]
    own: number
    below: Node[]
  }
  const top: Node[] = []
  const known = new Map<string, Node>()
  const nodeOf = (path: string): Node => {
    const old = known.get(path.toLowerCase())
    if (old) return old
    const up = parentOf(path)
    const above = up ? nodeOf(up) : null
    const n: Node = { path: joinPath(above?.path ?? '', levelOf(path)), feeds: [], own: 0, below: [] }
    known.set(path.toLowerCase(), n)
    ;(above?.below ?? top).push(n)
    return n
  }
  const out: FeedRow<F>[] = []
  const feeds = (g: { feeds: F[] }, path: string, depth: number) =>
    out.push(...g.feeds.map((f) => ({ key: 'f:' + f.id, name: f.title, path, depth, parent: false, open: false, unread: f.muted ? 0 : f.unread, feed: f })))
  for (const g of groups) {
    if (!g.category) continue
    const n = nodeOf(g.category)
    n.feeds = g.feeds
    n.own = g.unread
  }
  const total = (n: Node): number => n.own + n.below.reduce((s, c) => s + total(c), 0)
  const add = (n: Node, depth: number) => {
    const parent = n.below.length > 0 || n.feeds.length > 0
    const open = parent && !folded(n.path)
    out.push({ key: treeKey(n.path), name: levelOf(n.path), path: n.path, depth, parent, open, unread: total(n) })
    if (!open) return
    byName(n.below).forEach((c) => add(c, depth + 1))
    feeds(n, n.path, depth + 1)
  }
  const byName = (ns: Node[]) => [...ns].sort((a, b) => a.path.toLowerCase().localeCompare(b.path.toLowerCase()))
  byName(top).forEach((n) => add(n, 0))
  const loose = groups.find((g) => !g.category)
  if (loose) {
    const open = loose.feeds.length > 0 && !folded('')
    out.push({ key: treeKey(''), name: none, path: '', depth: 0, parent: loose.feeds.length > 0, open, unread: loose.unread })
    if (open) feeds(loose, '', 1)
  }
  return out
}

export type EntryState = 'unread' | 'all' | 'starred'
export type EntryView = '' | 'today' | 'later'
export type EntrySort = 'newest' | 'oldest'

/** What the screen shows, from the address: #/feeds?feed=…|category=…&view=…&show=…&sort=…&q=…&entry=… */
export interface FeedsPlace {
  feed: string
  category: string
  view: EntryView
  state: EntryState
  sort: EntrySort
  q: string
  entry: string
}

export function feedsPlace(q: Record<string, string>): FeedsPlace {
  const state = q.show === 'all' || q.show === 'starred' ? q.show : 'unread'
  const view = q.view === 'today' || q.view === 'later' ? q.view : ''
  const scoped = !!(q.feed || q.category)
  return {
    feed: q.feed ?? '',
    category: q.feed ? '' : (q.category ?? ''),
    view: scoped ? '' : view,
    state,
    sort: q.sort === 'oldest' ? 'oldest' : 'newest',
    q: q.q ?? '',
    entry: q.entry ?? '',
  }
}

/**
 * feedsHref is the address of a place; the defaults and empty parts are left
 * out. A place that names its state keeps show=unread when nothing else is
 * left, so the phone tells All unread from its menu of feeds (#/feeds).
 */
export function feedsHref(p: Partial<FeedsPlace>): string {
  const q = new URLSearchParams()
  if (p.feed) q.set('feed', p.feed)
  else if (p.category) q.set('category', p.category)
  else if (p.view) q.set('view', p.view)
  if (p.state && p.state !== 'unread') q.set('show', p.state)
  if (p.sort === 'oldest') q.set('sort', 'oldest')
  if (p.q) q.set('q', p.q)
  if (p.entry) q.set('entry', p.entry)
  if (p.state && !q.toString()) q.set('show', 'unread')
  const s = q.toString()
  return '#/feeds' + (s ? '?' + s : '')
}

/**
 * The address of Manage feeds: add opens the Add panel with an address,
 * replace opens it to find a new address for that feed, feed opens a feed's row.
 */
export function manageHref(p: { add?: string; replace?: string; feed?: string } = {}): string {
  const q = new URLSearchParams()
  if (p.add !== undefined) q.set('add', p.add)
  if (p.replace) q.set('replace', p.replace)
  if (p.feed) q.set('feed', p.feed)
  const s = q.toString()
  return '#/feeds/manage' + (s ? '?' + s : '')
}

/**
 * phonePane is the one pane the phone shows: Manage feeds; the entry when
 * one is open; the entries when a feed, a category or a view was picked
 * (the address has a query); else the menu of feeds.
 */
export function phonePane(q: Record<string, string>, manage = false): 'feeds' | 'entries' | 'entry' | 'manage' {
  if (manage) return 'manage'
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

/** startOfDay is local midnight of d. */
export function startOfDay(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate())
}

/**
 * rowTime is an entry's time in a list grouped by day: the time on today's
 * and yesterday's, the weekday within a week, else the date.
 */
export function rowTime(published: string, now: Date, locale: string): string {
  const d = new Date(published)
  const days = Math.round((startOfDay(now).getTime() - startOfDay(d).getTime()) / 86400000)
  if (days <= 1) return d.toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit' })
  if (days < 7) return d.toLocaleDateString(locale, { weekday: 'short' })
  if (d.getFullYear() === now.getFullYear()) return d.toLocaleDateString(locale, { day: 'numeric', month: 'short' })
  return d.toLocaleDateString(locale, { day: 'numeric', month: 'short', year: 'numeric' })
}

/** A day of the list: its entries, and its bounds for marking it read (RFC 3339). */
export interface DayGroup<R> {
  key: string // YYYY-MM-DD, local
  label: string
  since: string
  until: string
  rows: R[]
}

/**
 * dayGroups cuts a list (in its order) into days, local time: "Today",
 * "Yesterday", then the weekday and date, with the year when it is not
 * this year's.
 */
export function dayGroups<R extends { published: string }>(
  rows: R[],
  now: Date,
  locale: string,
  labels: { today: string; yesterday: string },
): DayGroup<R>[] {
  const out: DayGroup<R>[] = []
  const today = startOfDay(now).getTime()
  for (const r of rows) {
    const d = new Date(r.published)
    const start = startOfDay(d)
    const key = `${start.getFullYear()}-${String(start.getMonth() + 1).padStart(2, '0')}-${String(start.getDate()).padStart(2, '0')}`
    let g = out.find((x) => x.key === key)
    if (!g) {
      const days = Math.round((today - start.getTime()) / 86400000)
      const label =
        days === 0
          ? labels.today
          : days === 1
            ? labels.yesterday
            : start.toLocaleDateString(locale, {
                weekday: 'long',
                day: 'numeric',
                month: 'long',
                ...(start.getFullYear() !== now.getFullYear() ? { year: 'numeric' } : {}),
              })
      const end = new Date(start.getFullYear(), start.getMonth(), start.getDate() + 1)
      g = { key, label, since: start.toISOString(), until: end.toISOString(), rows: [] }
      out.push(g)
    }
    g.rows.push(r)
  }
  return out
}

/** paywalled: a title marked "[$]" (LWN's mark for subscriber-only articles). */
export function paywalled(title: string): boolean {
  return /^\s*\[\$\]/.test(title)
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

/** The reader's layouts: a list beside the entry, cards, or the entry alone. */
export type FeedsLayout = 'list' | 'cards' | 'reader'

/**
 * readerShown says whether the desktop shows the reader column: always
 * with the reader alone; in the list and the cards only while an entry is
 * open (a click on one opens it, Hide the reader closes it), so the
 * entries take the width otherwise.
 */
export function readerShown(layout: FeedsLayout, open: boolean): boolean {
  return layout === 'reader' || open
}

const layoutKey = 'life.feeds.layout'

export function readLayout(): FeedsLayout {
  try {
    const v = localStorage.getItem(layoutKey)
    if (v === 'cards' || v === 'reader') return v
  } catch {
    // storage unavailable
  }
  return 'list'
}

export function writeLayout(l: FeedsLayout) {
  try {
    if (l === 'list') localStorage.removeItem(layoutKey)
    else localStorage.setItem(layoutKey, l)
  } catch {
    // storage unavailable: the choice lasts until the app closes
  }
}

/** progress is how far a scrolled element is read, 0 to 1; 1 when it does not scroll. */
export function progress(scrollTop: number, scrollHeight: number, clientHeight: number): number {
  const max = scrollHeight - clientHeight
  if (max <= 1) return 1
  return Math.min(1, Math.max(0, scrollTop / max))
}

// ── Manage feeds ──

/** perWeek is the average of a feed's weekly counts, one decimal under 10. */
export function perWeek(weeks: number[]): number {
  if (!weeks.length) return 0
  const avg = weeks.reduce((a, b) => a + b, 0) / weeks.length
  return avg >= 10 ? Math.round(avg) : Math.round(avg * 10) / 10
}

/** sparkline is the points of an SVG polyline drawing counts in a w×h box, with 1 unit of margin. */
export function sparkline(counts: number[], w: number, h: number): string {
  if (!counts.length) return ''
  const top = Math.max(1, ...counts)
  const dx = counts.length > 1 ? (w - 2) / (counts.length - 1) : 0
  return counts
    .map((c, i) => {
      const x = 1 + i * dx
      const y = h - 1 - (c / top) * (h - 2)
      return `${+x.toFixed(1)},${+y.toFixed(1)}`
    })
    .join(' ')
}

/** silentDays: a feed with nothing new for this long is silent. */
export const silentDays = 60

/** What Manage feeds knows of a feed: the server's last read (absent offline) and its newest entry here. */
export interface FeedFacts {
  errors?: number
  gone?: boolean
  lastOK?: string
  lastFetch?: string
  last?: string // newest entry kept on this device
  created?: string // when the feed was added (ISO); a new feed is not silent
}

export type FeedHealthState = 'ok' | 'failing' | 'silent' | 'new'

/** healthOf sorts a feed: failing (the server's last reads failed, or it is gone), silent, new (no entry yet, added lately) or ok. */
export function healthOf(f: FeedFacts, now: Date): FeedHealthState {
  if (f.gone || (f.errors ?? 0) > 0) return 'failing'
  const day = 86400000
  if (!f.last) return f.created && now.getTime() - new Date(f.created).getTime() < 2 * day ? 'new' : 'silent'
  return now.getTime() - new Date(f.last).getTime() > silentDays * day ? 'silent' : 'ok'
}

/** failingDays is for how many whole days a failing feed has failed: since its last good read, else since it was added. */
export function failingDays(f: FeedFacts, now: Date): number {
  const since = f.lastOK || f.created
  if (!since) return 0
  return Math.max(0, Math.floor((now.getTime() - new Date(since).getTime()) / 86400000))
}

/** errorCode is the HTTP status of a feed's last error ("https://…: 404 Not Found" gives "404"), or "" when it names none. */
export function errorCode(lastError: string): string {
  return /(?:^|:\s)([45]\d\d)(?:\s|$)/.exec(lastError)?.[1] ?? ''
}

/** The columns Manage feeds sorts by. */
export type FeedColumn = 'title' | 'folder' | 'unread' | 'rate' | 'fetch'

export interface FeedRowLike {
  title: string
  category: string
  unread: number
  rate: number
  lastFetch: string // "" = unknown
}

/** sortFeedRows sorts the table by a column (titles break ties); desc reverses the column, not the ties. */
export function sortFeedRows<R extends FeedRowLike>(rows: R[], col: FeedColumn, desc: boolean): R[] {
  const name = (r: R) => r.title.toLowerCase()
  const cmp = (a: R, b: R): number => {
    switch (col) {
      case 'title':
        return 0
      case 'folder':
        return (a.category === '' ? 1 : 0) - (b.category === '' ? 1 : 0) || a.category.toLowerCase().localeCompare(b.category.toLowerCase())
      case 'unread':
        return a.unread - b.unread
      case 'rate':
        return a.rate - b.rate
      case 'fetch':
        return (a.lastFetch === '' ? 1 : 0) - (b.lastFetch === '' ? 1 : 0) || a.lastFetch.localeCompare(b.lastFetch)
    }
  }
  return [...rows].sort((a, b) => {
    const c = cmp(a, b)
    if (c !== 0) return desc ? -c : c
    return desc && col === 'title' ? name(b).localeCompare(name(a)) : name(a).localeCompare(name(b))
  })
}

/** refreshChoices are the fetch intervals offered, in minutes; 0 = the server's default. */
export const refreshChoices = [0, 15, 30, 60, 180, 360, 720, 1440, 10080]

/** plays reports whether an entry plays in the local player here (decision 0120): the player is on and found, and the entry has a video or audio to play. */
export function plays(e: { play?: string } | null | undefined, playerOn: boolean | undefined): boolean {
  return !!playerOn && !!e?.play
}

/** playerName is the player's program as buttons name it ("mpv", "vlc"): the base name of the command's first word, else of the default. */
export function playerName(command: string[] | null | undefined, fallback: string[] | null | undefined): string {
  const prog = (command?.length ? command : fallback)?.[0] ?? 'mpv'
  return (
    prog
      .split(/[\\/]/)
      .pop()
      ?.replace(/\.(exe|com)$/i, '') || 'mpv'
  )
}
