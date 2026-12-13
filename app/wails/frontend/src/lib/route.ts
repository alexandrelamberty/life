// Hash routes. The app is one page; the hash names the screen so the tray,
// the capture window and wikilinks can open any of them.

export interface Route {
  name: string // today, items, item (old links: redirects to items), edit, tasks, task, calendar, event, journal, entry, contacts, files, conflicts, collections, settings, capture, tray-menu, quick-list, quick-view, quick-file, quick-sharefile, quick-palette
  params: string[]
  query: Record<string, string>
}

export const itemTypes = ['memo', 'note', 'project', 'idea', 'article'] as const
export type ItemType = (typeof itemTypes)[number]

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
