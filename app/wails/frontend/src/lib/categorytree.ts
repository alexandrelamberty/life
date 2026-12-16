// The category tree of the Notes, Projects and Articles lists (decisions
// 0081, 0082): categories with their items under them, folders before
// files; dragging a category onto another moves it there. Pure, tested.

import { t } from './i18n.svelte'
import type { CategoryNode, ItemSummary } from './api'

/** A row of the tree view. */
export interface TreeRow {
  key: string // 'c:<path, lower case>', 'i:<item ID>' or 'none'
  kind: 'category' | 'item' | 'none' // 'none': the items without a category
  depth: number
  path: string // the category ('' for 'none'); an item's own category
  name: string // the level, or the item's title
  count: number // items shown in it and below (categories and 'none')
  empty: boolean // a category made on this device, holding nothing yet
  open: boolean
  parent: boolean // has rows under it
  item?: ItemSummary
}

/** treeKey is the key of a category in the open set. */
export function treeKey(path: string): string {
  return path === '' ? 'none' : 'c:' + path.toLowerCase()
}

/**
 * treeRows flattens the tree for display: each category, then (when it is
 * open) its lower categories and then its items, in the order given; the
 * items without a category, or whose category the tree does not know, come
 * last under 'none'. Counts are of the items given, so they follow the
 * list's filters.
 */
export function treeRows(nodes: CategoryNode[], items: ItemSummary[], open: Set<string>): TreeRow[] {
  const byCat = new Map<string, ItemSummary[]>()
  const known = new Set<string>()
  const walk = (ns: CategoryNode[]) => ns.forEach((n) => (known.add(n.path.toLowerCase()), walk(n.children ?? [])))
  walk(nodes)
  const loose: ItemSummary[] = []
  for (const it of items) {
    const c = (it.category ?? '').toLowerCase()
    if (!c || !known.has(c)) {
      loose.push(it)
      continue
    }
    byCat.set(c, [...(byCat.get(c) ?? []), it])
  }
  const count = (n: CategoryNode): number =>
    (byCat.get(n.path.toLowerCase())?.length ?? 0) + (n.children ?? []).reduce((s, c) => s + count(c), 0)

  const rows: TreeRow[] = []
  const itemRow = (it: ItemSummary, depth: number): TreeRow => ({
    key: 'i:' + it.id, kind: 'item', depth, path: it.category ?? '', name: it.title, count: 0,
    empty: false, open: false, parent: false, item: it,
  })
  const add = (ns: CategoryNode[], depth: number) => {
    for (const n of ns) {
      const key = treeKey(n.path)
      const own = byCat.get(n.path.toLowerCase()) ?? []
      const children = n.children ?? []
      const isOpen = open.has(key)
      rows.push({
        key, kind: 'category', depth, path: n.path, name: n.name, count: count(n), empty: n.empty,
        open: isOpen, parent: children.length + own.length > 0,
      })
      if (!isOpen) continue
      add(children, depth + 1)
      for (const it of own) rows.push(itemRow(it, depth + 1))
    }
  }
  add(nodes, 0)
  if (loose.length) {
    const isOpen = open.has('none')
    rows.push({ key: 'none', kind: 'none', depth: 0, path: '', name: t('categories.none'), count: loose.length, empty: false, open: isOpen, parent: true })
    if (isOpen) for (const it of loose) rows.push(itemRow(it, 1))
  }
  return rows
}

/** shownItems are the IDs of the item rows, in order: a Shift+click's range. */
export function shownItems(rows: TreeRow[]): string[] {
  return rows.filter((r) => r.kind === 'item').map((r) => r.item!.id)
}

/** levelOf is a category's last level. */
export function levelOf(path: string): string {
  const l = path.split(' / ')
  return l[l.length - 1]
}

/** parentOf is the category one level up ('' at the top). */
export function parentOf(path: string): string {
  const l = path.split(' / ')
  return l.slice(0, -1).join(' / ')
}

/** under says whether category c is cat or below it, case ignored. */
export function under(c: string, cat: string): boolean {
  const a = c.toLowerCase()
  const b = cat.toLowerCase()
  return b !== '' && (a === b || a.startsWith(b + ' / '))
}

/** joinPath puts a level under a category ('' = at the top). */
export function joinPath(parent: string, level: string): string {
  return parent ? parent + ' / ' + level : level
}

/**
 * dropTarget is where category from goes when dropped on category onto (''
 * = the top level): its new path, or null when the drop does nothing or is
 * not allowed (onto itself, below itself, or where it is already).
 */
export function dropTarget(from: string, onto: string): string | null {
  if (under(onto, from)) return null
  if (parentOf(from).toLowerCase() === onto.toLowerCase()) return null
  return joinPath(onto, levelOf(from))
}

/** openTo opens every level above a category, so it shows. */
export function openTo(open: Set<string>, path: string): Set<string> {
  const out = new Set(open)
  const l = path.split(' / ')
  for (let i = 1; i < l.length; i++) out.add(treeKey(l.slice(0, i).join(' / ')))
  return out
}

/** renamed moves the open categories along with a move from → to. */
export function renamed(open: Set<string>, from: string, to: string): Set<string> {
  const out = new Set<string>()
  for (const k of open) {
    const p = k.startsWith('c:') ? k.slice(2) : ''
    if (p && under(p, from)) out.add('c:' + (to + p.slice(from.length)).toLowerCase())
    else out.add(k)
  }
  return out
}
