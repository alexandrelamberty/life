// The category tree of the Notes, Projects and Articles lists (decisions
// 0081, 0082, 0109, 0110): categories with their counts and their items,
// empties dimmed or folded away; dragging a category onto another moves it
// there. Pure, tested.

import { t } from './i18n.svelte'
import type { CategoryNode, ItemSummary } from './api'

/** A row of the tree: a category, an item filed in the category above it, or No category. */
export interface TreeRow {
  key: string // 'c:<path, lower case>', 'i:<item id>', or 'none' for No category
  path: string // the category's; an item's: its category ('' for none)
  name: string // its level; in the empties' list, its whole path; '' for an item and No category
  depth: number
  count: number // items in it and below, of those given
  open: boolean
  parent: boolean // has lower categories or items shown when open
  item?: ItemSummary // an item row
}

/** The tree as shown (decision 0110). */
export interface TreeShown {
  rows: TreeRow[]
  empties: TreeRow[] // with hide empty on and the empties shown: below the fold
  emptyCount: number // categories with nothing in them or below
  all: number // every category of the tree
}

/** treeKey is the key of a category in the open set ('' is No category). */
export function treeKey(path: string): string {
  return path === '' ? 'none' : 'c:' + path.toLowerCase()
}

/** countsOf counts the items given by category, case ignored. */
export function countsOf(items: ItemSummary[]): Map<string, number> {
  const m = new Map<string, number>()
  for (const it of items) {
    const c = (it.category ?? '').toLowerCase()
    if (c) m.set(c, (m.get(c) ?? 0) + 1)
  }
  return m
}

/**
 * treeShown flattens the category tree for display (decisions 0109, 0110):
 * each category, then, when it is open, its lower categories and then the
 * items filed in it, in the order given; the items with no category (or one
 * the tree lacks) come last under No category. Counts are of the items given
 * (the list's filters) and include the lower categories. With hideEmpty, the
 * categories holding nothing leave the tree; with showEmpties they are listed
 * after it, each by its whole path. With filtered (the list is filtered),
 * the empty categories are left out with no fold; with expand (a text
 * filter), every category holding something is open.
 */
export function treeShown(
  nodes: CategoryNode[],
  items: ItemSummary[],
  open: Set<string>,
  opt: { hideEmpty?: boolean; showEmpties?: boolean; filtered?: boolean; expand?: boolean } = {},
): TreeShown {
  const known = new Set<string>()
  const index = (ns: CategoryNode[]) =>
    ns.forEach((n) => {
      known.add(n.path.toLowerCase())
      index(n.children ?? [])
    })
  index(nodes)
  const filed = new Map<string, ItemSummary[]>()
  const loose: ItemSummary[] = []
  for (const it of items) {
    const c = (it.category ?? '').toLowerCase()
    if (c && known.has(c)) filed.set(c, [...(filed.get(c) ?? []), it])
    else loose.push(it)
  }
  const own = countsOf(items)
  const totals = new Map<CategoryNode, number>()
  const total = (n: CategoryNode): number => {
    const v = (own.get(n.path.toLowerCase()) ?? 0) + (n.children ?? []).reduce((s, c) => s + total(c), 0)
    totals.set(n, v)
    return v
  }
  nodes.forEach(total)
  let all = 0
  let emptyCount = 0
  const walk = (ns: CategoryNode[]) =>
    ns.forEach((n) => {
      all++
      if (totals.get(n) === 0) emptyCount++
      walk(n.children ?? [])
    })
  walk(nodes)

  const hide = !!opt.hideEmpty || !!opt.filtered
  const itemRows = (list: ItemSummary[], path: string, depth: number): TreeRow[] =>
    list.map((it) => ({ key: 'i:' + it.id, path, name: '', depth, count: 0, open: false, parent: false, item: it }))
  const row = (n: CategoryNode, depth: number, isOpen: boolean, parent: boolean, name = n.name): TreeRow => ({
    key: treeKey(n.path), path: n.path, name, depth, count: totals.get(n) ?? 0, open: isOpen, parent,
  })
  const opened = (key: string, count: number) => open.has(key) || (!!opt.expand && count > 0)
  const rows: TreeRow[] = []
  const add = (ns: CategoryNode[], depth: number, out: TreeRow[], keepEmpty: boolean) => {
    for (const n of ns) {
      if (!keepEmpty && hide && totals.get(n) === 0) continue
      const kids = (n.children ?? []).filter((c) => keepEmpty || !(hide && totals.get(c) === 0))
      const mine = filed.get(n.path.toLowerCase()) ?? []
      const parent = kids.length > 0 || mine.length > 0
      const isOpen = parent && opened(treeKey(n.path), totals.get(n) ?? 0)
      out.push(row(n, depth, isOpen, parent))
      if (isOpen) {
        add(kids, depth + 1, out, keepEmpty)
        out.push(...itemRows(mine, n.path, depth + 1))
      }
    }
  }
  add(nodes, 0, rows, false)
  if (loose.length) {
    const isOpen = opened('none', loose.length)
    rows.push({ key: 'none', path: '', name: '', depth: 0, count: loose.length, open: isOpen, parent: true })
    if (isOpen) rows.push(...itemRows(loose, '', 1))
  }

  const empties: TreeRow[] = []
  if (opt.hideEmpty && !opt.filtered && opt.showEmpties) {
    // the highest empty categories, each by its whole path, then below it as usual
    const top = (ns: CategoryNode[]) =>
      ns.forEach((n) => {
        if (totals.get(n) !== 0) return top(n.children ?? [])
        const kids = n.children ?? []
        const isOpen = kids.length > 0 && open.has(treeKey(n.path))
        empties.push(row(n, 0, isOpen, kids.length > 0, n.path))
        if (isOpen) add(kids, 1, empties, true)
      })
    top(nodes)
  }
  return { rows, empties, emptyCount, all }
}

/** What a key does in the tree: the row to focus, or a row to open or close. */
export type TreeMove = { focus: string } | { toggle: string; open: boolean } | null

/**
 * treeMove is what an arrow, Home or End does on row current (a key; ''
 * when none): up and down move, Right opens a closed category or goes into
 * an open one, Left closes an open one or goes to the one above.
 */
export function treeMove(rows: TreeRow[], current: string, key: string): TreeMove {
  if (!rows.length) return null
  const i = rows.findIndex((r) => r.key === current)
  const r = rows[i]
  switch (key) {
    case 'ArrowDown':
      return { focus: rows[i < 0 ? 0 : Math.min(i + 1, rows.length - 1)].key }
    case 'ArrowUp':
      return { focus: rows[i < 0 ? 0 : Math.max(i - 1, 0)].key }
    case 'Home':
      return { focus: rows[0].key }
    case 'End':
      return { focus: rows[rows.length - 1].key }
    case 'ArrowRight':
      if (!r) return { focus: rows[0].key }
      if (!r.parent) return null
      if (!r.open) return { toggle: r.key, open: true }
      return rows[i + 1] && rows[i + 1].depth > r.depth ? { focus: rows[i + 1].key } : null
    case 'ArrowLeft':
      if (!r) return { focus: rows[0].key }
      if (r.open) return { toggle: r.key, open: false }
      for (let j = i - 1; j >= 0; j--) if (rows[j].depth < r.depth) return { focus: rows[j].key }
      return null
  }
  return null
}

/** allPaths are every category of the tree, parents first. */
export function allPaths(nodes: CategoryNode[]): string[] {
  const out: string[] = []
  const walk = (ns: CategoryNode[]) => ns.forEach((n) => (out.push(n.path), walk(n.children ?? [])))
  walk(nodes)
  return out
}

/** mergeTargets are the categories path can merge into: not itself, nothing below it. */
export function mergeTargets(paths: string[], path: string): string[] {
  return paths.filter((p) => !under(p, path))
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

/**
 * itemsToMove are the items a drop on category onto ('' = none) changes:
 * the selection when the dragged item is in it, else that item alone,
 * without those already filed there.
 */
export function itemsToMove(items: ItemSummary[], dragged: string, picked: string[], onto: string): string[] {
  const ids = new Set(picked.includes(dragged) ? picked : [dragged])
  return items.filter((it) => ids.has(it.id) && (it.category ?? '').toLowerCase() !== onto.toLowerCase()).map((it) => it.id)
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
