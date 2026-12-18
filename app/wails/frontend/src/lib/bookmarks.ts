// Bookmarks in the app (decision 0114).

/** faviconHost is the host whose icon /favicon/<host> serves for a URL:
 *  lower-case, with its port; "" for a URL that is not http(s). */
export function faviconHost(url: string): string {
  try {
    const u = new URL(url)
    if (u.protocol !== 'http:' && u.protocol !== 'https:') return ''
    return u.host.toLowerCase()
  } catch {
    return ''
  }
}

/** siteLabel is a URL as a bookmark row shows it: the host without "www."
 *  and the path, no scheme, no trailing slash; the URL itself when it is
 *  not a web address (a bookmarklet, a file). */
export function siteLabel(url: string): string {
  try {
    const u = new URL(url)
    if (u.protocol !== 'http:' && u.protocol !== 'https:') return url
    const path = (u.pathname + u.search).replace(/\/$/, '')
    return u.host.replace(/^www\./, '') + path
  } catch {
    return url
  }
}

/** looksLikeURL says whether text pasted or copied is a web address worth
 *  offering as a new bookmark. */
export function looksLikeURL(text: string): boolean {
  const s = text.trim()
  if (/\s/.test(s) || s.length > 4096) return false
  if (/^https?:\/\/[^/\s]+\.[^/\s]+/i.test(s)) return true
  return /^[\w-]+(\.[\w-]+)+(:\d+)?(\/\S*)?$/.test(s) && !/^\d+(\.\d+)+$/.test(s)
}

/** sharedURL is the link in text shared from another app (Android, decision
 *  0114): the first http(s) URL in it, else the text itself when it is a
 *  bare address; "" when it holds none. Browsers share the URL alone; other
 *  apps often put a title or a sentence before it. */
export function sharedURL(text: string): string {
  const m = text.match(/https?:\/\/[^\s<>"]+/i)
  if (m) return m[0].replace(/[.,;:!?)\]}'"»]+$/, '')
  return looksLikeURL(text) ? text.trim() : ''
}

// The Bookmarks screen (decision 0119): the library and triage.

/** The views of the library; archived is reached from the Status filter. */
export const bookmarkViews = ['all', 'unsorted', 'later', 'week', 'duplicates', 'broken', 'archived'] as const
export type BookmarkView = (typeof bookmarkViews)[number]

export const bookmarkSorts = ['folder', 'title', 'site', 'added', 'tags', 'link', 'opened'] as const
export type BookmarkSort = (typeof bookmarkSorts)[number]

export const bookmarkStatuses = ['later', 'reading', 'read', 'none', 'archived'] as const
export const bookmarkAdded = ['week', 'month', 'year'] as const

/** What the library shows, from the address:
 *  #/bookmarks?view=…|folder=…&sub=0&tag=…&site=…&status=…&added=…&q=…&sort=…&desc=1&open=…&notebook=… */
export interface BookmarksPlace {
  view: BookmarkView
  folder: string
  exact: boolean // the folder alone, not its subfolders (sub=0)
  tag: string
  site: string
  status: string // later, reading, read, none; archived is the archived view
  added: string
  q: string
  sort: BookmarkSort
  desc: boolean
  open: string // the bookmark opened in place
  notebook: string
}

const oneOf = <T extends string>(list: readonly T[], v: string | undefined, def: T): T => (list.includes(v as T) ? (v as T) : def)

/** bookmarksPlace reads the address. A folder wins over a view; Status
 *  archived is the archived view. Added this week sorts newest first by default. */
export function bookmarksPlace(q: Record<string, string>): BookmarksPlace {
  const folder = q.folder ?? ''
  let view = folder ? 'all' : oneOf(bookmarkViews, q.view, 'all')
  let status = oneOf(['', ...bookmarkStatuses], q.status, '')
  if (status === 'archived') {
    view = 'archived'
    status = ''
  }
  const defSort: BookmarkSort = view === 'week' || view === 'unsorted' ? 'added' : 'folder'
  const sort = oneOf(bookmarkSorts, q.sort, defSort)
  return {
    view,
    folder,
    exact: !!folder && q.sub === '0',
    tag: q.tag ?? '',
    site: q.site ?? '',
    status,
    added: oneOf(['', ...bookmarkAdded], q.added, ''),
    q: q.q ?? '',
    sort,
    desc: q.desc === undefined ? view === 'week' && sort === 'added' : q.desc === '1',
    open: q.open ?? '',
    notebook: q.notebook ?? '',
  }
}

/** bookmarksHref is the address of a place; defaults and empty parts are left out. */
export function bookmarksHref(p: Partial<BookmarksPlace>): string {
  const q = new URLSearchParams()
  if (p.folder) {
    q.set('folder', p.folder)
    if (p.exact) q.set('sub', '0')
  } else if (p.view && p.view !== 'all') {
    if (p.view === 'archived') q.set('status', 'archived')
    else q.set('view', p.view)
  }
  if (p.tag) q.set('tag', p.tag)
  if (p.site) q.set('site', p.site)
  if (p.status && p.view !== 'archived') q.set('status', p.status)
  if (p.added) q.set('added', p.added)
  if (p.q) q.set('q', p.q)
  // Sort and direction only when they differ from the place's defaults.
  if (p.sort && p.sort !== bookmarksPlace(Object.fromEntries(q)).sort) q.set('sort', p.sort)
  if (p.desc !== undefined && p.desc !== bookmarksPlace(Object.fromEntries(q)).desc) q.set('desc', p.desc ? '1' : '0')
  if (p.notebook) q.set('notebook', p.notebook)
  if (p.open) q.set('open', p.open)
  const s = q.toString()
  return '#/bookmarks' + (s ? '?' + s : '')
}

export type TriageMode = 'one' | 'batch'

/** triageHref is the address of triage: one by one (id: the bookmark shown) or batch. */
export function triageHref(p: { mode?: TriageMode; id?: string } = {}): string {
  const q = new URLSearchParams()
  if (p.mode === 'batch') q.set('mode', 'batch')
  else if (p.id) q.set('id', p.id)
  const s = q.toString()
  return '#/bookmarks/triage' + (s ? '?' + s : '')
}

/**
 * bookmarksRedirect is where the bookmarks' item list of v0.10's first
 * phases goes (decision 0119): #/items/bookmark opens the Bookmarks screen,
 * keeping a link shared from Android (add=) and a notebook. A bookmark open
 * in the list (id=) or edited (edit=) stays where it is.
 */
export function bookmarksRedirect(r: { name: string; params: string[]; query: Record<string, string> }): string | null {
  if (r.name !== 'items' || r.params[0] !== 'bookmark') return null
  if (r.query.id || r.query.edit) return null
  const q = new URLSearchParams()
  if (r.query.add !== undefined) q.set('add', r.query.add)
  if (r.query.notebook) q.set('notebook', r.query.notebook)
  const s = q.toString()
  return '#/bookmarks' + (s ? '?' + s : '')
}

/** The one pane the phone shows: triage; the list when the address picks something; else the menu. */
export function bookmarksPane(params: string[], q: Record<string, string>): 'side' | 'list' | 'triage' {
  if (params[0] === 'triage') return 'triage'
  return Object.keys(q).some((k) => k !== 'add') ? 'list' : 'side'
}

export type BookmarksLayout = 'list' | 'cards' | 'folders'
const layoutKey = 'life.bookmarks.layout'

/** readLayout is the library's layout kept on this device; list by default. */
export function readLayout(store: Pick<Storage, 'getItem'> | null = globalThis.localStorage ?? null): BookmarksLayout {
  try {
    return oneOf(['list', 'cards', 'folders'], store?.getItem(layoutKey) ?? '', 'list')
  } catch {
    return 'list'
  }
}

export function writeLayout(l: BookmarksLayout, store: Pick<Storage, 'setItem'> | null = globalThis.localStorage ?? null) {
  try {
    store?.setItem(layoutKey, l)
  } catch {
    // storage unavailable
  }
}

/**
 * select is the selection after a click on id in a list shown in order:
 * a plain click picks it alone (or clears it when it was the only one),
 * toggle (Ctrl) adds or removes it, range (Shift) adds everything from the
 * anchor to it. The anchor is the last row clicked without Shift.
 */
export function select(order: string[], selected: string[], anchor: string, id: string, how: 'one' | 'toggle' | 'range'): string[] {
  if (how === 'toggle') return selected.includes(id) ? selected.filter((x) => x !== id) : [...selected, id]
  if (how === 'range') {
    const a = order.indexOf(anchor)
    const b = order.indexOf(id)
    if (a < 0 || b < 0) return selected.includes(id) ? selected : [...selected, id]
    const span = order.slice(Math.min(a, b), Math.max(a, b) + 1)
    return [...selected, ...span.filter((x) => !selected.includes(x))]
  }
  return selected.length === 1 && selected[0] === id ? [] : [id]
}

/** folderCrumbs splits a category into its levels, for the title "Toolbar › AI". */
export function folderCrumbs(category: string): string[] {
  return category
    .split(' / ')
    .map((s) => s.trim())
    .filter(Boolean)
}

/** The part of a bookmark row an action changes, to undo it. */
export interface Undoable {
  id: string
  category: string
  read_status: string
  archived: boolean
  tags: string[]
}

/**
 * undoExprs are the `set` expressions that put a bookmark back as it was
 * before an action: its folder, read state and archived flag, and without
 * the tags the action added.
 */
export function undoExprs(before: Undoable, addedTags: string[] = []): string[] {
  const out = [`category=${before.category}`, `read_status=${before.read_status}`, `archived=${before.archived}`]
  const added = addedTags.filter((t) => !before.tags.includes(t))
  if (added.length) out.push(`tags-=${added.join(',')}`)
  return out
}

const sortedKey = 'life.bookmarks.sorted'

/** dayKey is the local day of d as YYYY-MM-DD. */
export function dayKey(d: Date): string {
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

/** sortedToday is how many bookmarks triage filed today on this device. */
export function sortedToday(now: Date, store: Pick<Storage, 'getItem'> | null = globalThis.localStorage ?? null): number {
  try {
    const [day, n] = (store?.getItem(sortedKey) ?? '').split(':')
    return day === dayKey(now) ? Number(n) || 0 : 0
  } catch {
    return 0
  }
}

/** countSorted adds n (negative to undo) to today's count and returns it. */
export function countSorted(now: Date, n: number, store: Pick<Storage, 'getItem' | 'setItem'> | null = globalThis.localStorage ?? null): number {
  const v = Math.max(0, sortedToday(now, store) + n)
  try {
    store?.setItem(sortedKey, `${dayKey(now)}:${v}`)
  } catch {
    // storage unavailable
  }
  return v
}

/** The browsers' names by ID (core/bookmarks.Browsers), for "Firefox import". */
const browserNames: Record<string, string> = {
  firefox: 'Firefox',
  chrome: 'Chrome',
  chromium: 'Chromium',
  brave: 'Brave',
  edge: 'Edge',
  vivaldi: 'Vivaldi',
}

/**
 * origin reads a bookmark's added_via (decision 0119): the kind, for a
 * translated label, and the browser of an import. "" says nothing is known.
 */
export function origin(via: string): { kind: '' | 'import' | 'file' | 'share' | 'browser' | 'app' | 'cli' | 'mcp' | 'feed'; browser: string } {
  if (via.startsWith('import:')) {
    const b = via.slice('import:'.length)
    return b === 'file' ? { kind: 'file', browser: '' } : { kind: 'import', browser: browserNames[b] ?? b }
  }
  const kinds = ['share', 'browser', 'app', 'cli', 'mcp', 'feed'] as const
  return { kind: (kinds as readonly string[]).includes(via) ? (via as (typeof kinds)[number]) : '', browser: '' }
}
