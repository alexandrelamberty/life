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

/** levels splits a category into its levels: "Toolbar / AI" → ["Toolbar", "AI"]. */
function levels(category: string): string[] {
  return category
    .split(' / ')
    .map((s) => s.trim())
    .filter(Boolean)
}

/**
 * barRoot is the browsers' toolbar folder, the root every browser has
 * (decision 0113). The library keeps it out of sight (decision 0119): its
 * subfolders show at the top, and "Toolbar / AI" reads "AI". Categories
 * keep it, so imports, exports and browser sync are unchanged.
 */
export const barRoot = 'Toolbar'

/** isBarRoot says whether path is the toolbar root itself. */
export const isBarRoot = (path: string) => path.trim().toLowerCase() === barRoot.toLowerCase()

/** folderCrumbs splits a category into the levels shown, the toolbar root left out ("Toolbar / AI" → ["AI"]; "Toolbar" alone stays). */
export function folderCrumbs(category: string): string[] {
  const l = levels(category)
  return l.length > 1 && isBarRoot(l[0]) ? l.slice(1) : l
}

/** crumbPaths pairs each level shown of a category with the category it opens: "Toolbar / AI / Agents" → AI (Toolbar / AI), Agents (…). */
export function crumbPaths(category: string): { name: string; path: string }[] {
  const l = levels(category)
  const skip = l.length - folderCrumbs(category).length
  return l.slice(skip).map((name, i) => ({ name, path: l.slice(0, skip + i + 1).join(' / ') }))
}

/** shownFolder is a category as the library shows it: "Toolbar / AI / Agents" → "AI / Agents". */
export const shownFolder = (category: string) => folderCrumbs(category).join(' / ')

/**
 * folderPath turns a folder typed or picked as shown back into its
 * category: a folder under the toolbar root first, else one that exists as
 * typed, else a new one under the toolbar root when the library has one
 * (the top level the library shows), else as typed. known lists every
 * category.
 */
export function folderPath(shown: string, known: string[]): string {
  const typed = levels(shown).join(' / ')
  if (!typed) return ''
  const has = (p: string) => known.some((k) => k.toLowerCase() === p.toLowerCase())
  const find = (p: string) => known.find((k) => k.toLowerCase() === p.toLowerCase()) ?? p
  const under = `${barRoot} / ${typed}`
  if (has(under)) return find(under)
  if (has(typed) || isBarRoot(levels(typed)[0])) return find(typed)
  return known.some((k) => isBarRoot(levels(k)[0] ?? '')) ? under : typed
}

/** shownFolders lists the categories as shown, each once, for a folder picker. */
export function shownFolders(known: string[]): string[] {
  return [...new Set(known.map(shownFolder))]
}

/**
 * liftBar returns the folder tree as the library shows it: the toolbar
 * root's subfolders at the top level with the other roots, sorted by name.
 * The root itself stays (holding only its own bookmarks; open it with
 * exact) when bookmarks sit directly in it.
 */
export function liftBar<T extends { name: string; path: string; count: number; total: number; children?: T[] | null }>(tree: T[]): T[] {
  const bar = tree.find((n) => isBarRoot(n.path))
  if (!bar) return tree
  const out = [...tree.filter((n) => n !== bar), ...(bar.children ?? [])]
  out.sort((a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: 'base' }))
  if (bar.count > 0 || !(bar.children ?? []).length) out.push({ ...bar, children: [], total: bar.count })
  return out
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
