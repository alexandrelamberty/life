// An item list's address and its filter (decision 0099). The list's query
// string is the filter: Items.svelte reads it, and a saved filter keeps it
// under a name, so the menu opens the same list and counts it with the same
// filter.
//
// Keys: notebook, tag, category, status, archived (only, include), and
// uncategorized=1 (no category), only=pinned, period=today|week|month|year
// (updated in that calendar period, in local time). id, edit, sort and
// pinned (pinned first) choose what is shown, not what is listed.

import { t, type Key } from './i18n.svelte'
import { addDays, startOfDay, startOfWeek, type WeekStart } from './dates'
import { href } from './route'
import type { ItemFilter, SavedFilter } from './api'

export const periods = ['today', 'week', 'month', 'year'] as const
export type Period = (typeof periods)[number]

/** isPeriod reports whether p is a period a list understands. */
export const isPeriod = (p: string): p is Period => (periods as readonly string[]).includes(p)

/** periodRange is the calendar period p around now, in local time: from
 * its first moment, before the next period's. */
export function periodRange(p: string, now: Date, weekStart: WeekStart = 'monday'): { from: Date; before: Date } | null {
  switch (p) {
    case 'today': {
      const from = startOfDay(now)
      return { from, before: addDays(from, 1) }
    }
    case 'week': {
      const from = startOfWeek(now, weekStart)
      return { from, before: addDays(from, 7) }
    }
    case 'month':
      return { from: new Date(now.getFullYear(), now.getMonth(), 1), before: new Date(now.getFullYear(), now.getMonth() + 1, 1) }
    case 'year':
      return { from: new Date(now.getFullYear(), 0, 1), before: new Date(now.getFullYear() + 1, 0, 1) }
  }
  return null
}

/** The keys that choose what is shown, not what is listed. */
const viewKeys = ['id', 'edit', 'sort', 'pinned']

/** filterOf is the service filter of the list of type ("" for every item,
 * an item type, or board) with query q; the caller adds the order and the
 * limit. */
export function filterOf(type: string, q: Record<string, string>, now: Date, weekStart: WeekStart = 'monday'): ItemFilter {
  const range = periodRange(q.period ?? '', now, weekStart)
  return {
    // Whiteboards are notes (decision 0089): their own list, not in Notes.
    type: type === 'board' ? 'note' : type,
    boards: type === 'board' ? 'only' : type === 'note' ? 'exclude' : '',
    tags: q.tag ? [q.tag] : [],
    status: q.status ?? '',
    category: q.uncategorized ? '' : (q.category ?? ''),
    no_category: !!q.uncategorized,
    text: q.text ?? '',
    notebook: q.notebook ?? '',
    archived: q.archived ?? '',
    pinned: q.only === 'pinned',
    pinned_first: false,
    sort: '',
    limit: 0,
    updated_from: range ? range.from.toISOString() : '',
    updated_before: range ? range.before.toISOString() : '',
  }
}

/** filterQuery is the part of a list's query that filters it, sorted, so
 * two addresses of the same list compare equal. */
export function filterQuery(q: Record<string, string> | URLSearchParams): string {
  const p = new URLSearchParams(q instanceof URLSearchParams ? q : Object.entries(q))
  for (const k of viewKeys) p.delete(k)
  for (const [k, v] of [...p]) if (!v) p.delete(k)
  p.sort()
  return p.toString()
}

/** hasFilter reports whether a list's query filters it at all. */
export const hasFilter = (q: Record<string, string>) => filterQuery(q) !== ''

/** savedHref is the address of the list a saved filter opens. */
export function savedHref(f: Pick<SavedFilter, 'type' | 'query'>): string {
  const q = f.query.replace(/^\?/, '')
  return href('items', f.type || undefined) + (q ? '?' + q : '')
}

/** isSavedRoute reports whether the list shown (its type and query) is the
 * one saved filter f opens. */
export function isSavedRoute(name: string, params: string[], q: Record<string, string>, f: Pick<SavedFilter, 'type' | 'query'>): boolean {
  return name === 'items' && (params[0] ?? '') === f.type && filterQuery(q) === filterQuery(new URLSearchParams(f.query))
}

/** The part of a default name each period gives: "#linux · this month". */
const periodNames: Record<Period, Key> = {
  today: 'filter.name.today',
  week: 'filter.name.week',
  month: 'filter.name.month',
  year: 'filter.name.year',
}

/** defaultName is the name offered for a new saved filter: what it keeps,
 * most telling first: "#linux · this month", "Pinned", "No category". */
export function defaultName(type: string, q: Record<string, string>, typesName: (type: string) => string, notebookName = (slug: string) => slug): string {
  const parts: string[] = []
  if (q.text) parts.push(`“${q.text}”`)
  if (q.tag) parts.push('#' + q.tag)
  if (q.category && !q.uncategorized) parts.push(q.category)
  if (q.uncategorized) parts.push(t('filter.name.no_category'))
  if (q.only === 'pinned') parts.push(t('filter.name.pinned'))
  if (q.notebook) parts.push(notebookName(q.notebook))
  if (q.status) parts.push(q.status)
  if (q.archived === 'only') parts.push(t('filter.name.archived'))
  if (type && (parts.length === 0 || type === 'board')) parts.unshift(typesName(type))
  if (isPeriod(q.period ?? '')) parts.push(t(periodNames[q.period as Period]))
  return parts.join(' · ') || t('filter.name.all')
}

// The saved filters as the menu orders them; each change gives a new list.

export function renamed(list: SavedFilter[], id: string, name: string): SavedFilter[] {
  return list.map((f) => (f.id === id ? { ...f, name } : f))
}

export function removed(list: SavedFilter[], id: string): SavedFilter[] {
  return list.filter((f) => f.id !== id)
}

/** moved moves the filter id by one place up (-1) or down (+1). */
export function moved(list: SavedFilter[], id: string, by: -1 | 1): SavedFilter[] {
  const i = list.findIndex((f) => f.id === id)
  const j = i + by
  if (i < 0 || j < 0 || j >= list.length) return list
  const out = [...list]
  ;[out[i], out[j]] = [out[j], out[i]]
  return out
}
