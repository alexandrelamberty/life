// Hash routes. The app is one page; the hash names the screen so the tray,
// the capture window and wikilinks can open any of them.

export interface Route {
  name: string // today, website, items, boards, item (old links: redirects to items), edit, tasks, task, calendar, event, journal, entry, contacts, bookmarks, feeds, files, shopping (from Today only), conflicts, collections, settings, capture, tray-menu, quick-list, quick-view, quick-file, quick-sharefile, quick-palette
  params: string[]
  query: Record<string, string>
}

export const itemTypes = ['memo', 'note', 'project', 'idea', 'article', 'page', 'news', 'work', 'gallery', 'bookmark', 'feed'] as const
export type ItemType = (typeof itemTypes)[number]

/** publishableTypes go on the website: documents, not bookmarks and feeds (decision 0112). */
export const publishableTypes: readonly ItemType[] = itemTypes.filter((t) => t !== 'bookmark' && t !== 'feed')

/**
 * webTypes are the website family (decision 0127): written for the site,
 * published by their status (draft, published; a later date schedules),
 * shown in the Website area and not in All items (decision 0128).
 */
export const webTypes: readonly ItemType[] = ['article', 'page', 'news', 'work', 'gallery']

/** isWebType: a website type, published by its status rather than the globe. */
export const isWebType = (t: string) => (webTypes as readonly string[]).includes(t)

/** globeTypes are the user's own items, put on the website with the globe. */
export const globeTypes: readonly ItemType[] = publishableTypes.filter((t) => !isWebType(t))

/** sectionTypes are the types a site section can take, as a new site lists them (core/site SectionTypes). */
export const sectionTypes = ['memo', 'whiteboard', 'note', 'project', 'idea', 'article', 'news', 'work', 'gallery'] as const

/** parseRoute reads a location hash such as "#/items/note?tag=go". */
export function parseRoute(hash: string): Route {
  const raw = hash.replace(/^#\/?/, '')
  const [path, qs = ''] = raw.split('?', 2)
  const parts = path.split('/').filter(Boolean).map(decodeURIComponent)
  const query: Record<string, string> = {}
  for (const [k, v] of new URLSearchParams(qs)) query[k] = v
  return { name: parts[0] ?? 'today', params: parts.slice(1), query }
}

/** href builds a hash for a route; empty parts are dropped. */
export function href(name: string, ...params: (string | undefined)[]): string {
  const p = params.filter((x): x is string => !!x).map(encodeURIComponent)
  return '#/' + [name, ...p].join('/')
}

/**
 * itemHref is where an item opens: the list of its type with the item
 * selected (list, text and properties side by side). Given the hash of an
 * items list it came from that shows this type, it keeps that list's filters.
 */
export function itemHref(type: string, id: string, from = ''): string {
  // Whiteboards have their own screen (decision 0108).
  if (type === 'board') return href('boards', id)
  // Feeds are edited in Manage feeds, on their own screen (decision 0122).
  if (type === 'feed') return feedSettingsHref(id)
  return listHref(type, from, { id })
}

/**
 * itemEditHref is where an item is edited: in the list of its type, the
 * editor in place of the item's text (decision 0036). edit names the edit
 * buffer; an item already saved is also selected (id), so its properties
 * stay beside the editor. Like itemHref, it keeps the filters of the list
 * it came from.
 */
export function itemEditHref(type: string, draftId: string, isNew: boolean, from = ''): string {
  return listHref(type, from, isNew ? { id: '', edit: draftId } : { id: draftId, edit: draftId })
}

/** listHref is the list of type (or the list from came from, if it shows this type) with set applied. */
function listHref(type: string, from: string, set: Record<string, string>): string {
  const r = from ? parseRoute(from) : null
  const same = r?.name === 'items' && (!r.params[0] || r.params[0] === type)
  const p = new URLSearchParams(same ? r.query : {})
  p.delete('edit')
  for (const [k, v] of Object.entries(set)) {
    if (v) p.set(k, v)
    else p.delete(k)
  }
  const s = p.toString()
  return href('items', same ? r.params[0] : type) + (s ? '?' + s : '')
}

/**
 * boardsRedirect is where an older whiteboards address goes (decision
 * 0108): the list of boards (#/items/board) and a board in it (?id=) open
 * the Whiteboards screen. A list with filters (a saved filter) stays.
 */
export function boardsRedirect(r: Route): string | null {
  if (r.name !== 'items' || r.params[0] !== 'board') return null
  const keys = Object.keys(r.query)
  if (keys.length === 0) return href('boards')
  if (keys.length === 1 && r.query.id) return href('boards', r.query.id)
  return null
}

/** feedSettingsHref opens a feed's settings in Manage feeds (#/feeds/manage?feed=). */
function feedSettingsHref(id: string): string {
  return href('feeds', 'manage') + (id ? '?feed=' + encodeURIComponent(id) : '')
}

/**
 * feedsRedirect is where the generic list of feeds goes (decision 0122):
 * #/items/feed, with its filters, a feed open (?id=) or edited (?edit=),
 * opens Manage feeds, at that feed's settings. Feeds have no editor of
 * their own in the items list.
 */
export function feedsRedirect(r: Route): string | null {
  if (r.name !== 'items' || r.params[0] !== 'feed') return null
  return feedSettingsHref(r.query.id || r.query.edit || '')
}

/**
 * routeFor is where an object opens, by its kind as the services give it:
 * an item type, or event, task, journal, contact. "" (a missing target) has none.
 */
export function routeFor(kind: string, id: string): string | null {
  if (!kind || !id) return null
  if ((itemTypes as readonly string[]).includes(kind)) return itemHref(kind, id)
  switch (kind) {
    case 'event':
      return href('event', id)
    case 'task':
      return href('task', id)
    case 'journal':
      return href('entry', id)
    case 'contact':
      return href('contacts', id)
  }
  return null
}
