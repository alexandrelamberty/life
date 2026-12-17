// The category tree of the Notes, Projects and Articles lists (decisions
// 0081, 0082, 0109): categories with their counts, empties dimmed or
// folded away, a search that keeps the levels above a match; dragging a
// category onto another moves it there. Pure, tested.

import { t } from './i18n.svelte'
import type { CategoryNode, ItemSummary } from './api'

/** A row of the tree: a category. */
export interface TreeRow {
  key: string // 'c:<path, lower case>'
  path: string
  name: string // its level; in the empties' list, its whole path
  depth: number
  count: number // items in it and below, of those given
  open: boolean
  parent: boolean // has lower categories shown when open
  match: boolean // its level holds the search
}

/** The tree as shown (decision 0109). */
export interface TreeShown {
  rows: TreeRow[]
  empties: TreeRow[] // with hide empty on and the empties shown: below the fold
  emptyCount: number // categories with nothing in them or below
  matches: number // categories whose level holds the search
  all: number // every category of the tree
}

/** treeKey is the key of a category in the open set. */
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
 * treeShown flattens the category tree for display (decision 0109): each
 * category, then, when it is open, its lower ones. Counts are of the items
 * given (the list's filters) and include the lower categories. With
 * hideEmpty, the categories holding nothing leave the tree; with
 * showEmpties they are listed after it, each by its whole path. A search
 * (case ignored) keeps the categories whose level holds it, everything
 * below them as usual, and the levels above them, open; empties stay.
 */
export function treeShown(
  nodes: CategoryNode[],
  items: ItemSummary[],
  open: Set<string>,
  opt: { hideEmpty?: boolean; showEmpties?: boolean; query?: string } = {},
): TreeShown {
  const own = countsOf(items)
  const totals = new Map<CategoryNode, number>()
  const total = (n: CategoryNode): number => {
    const v = (own.get(n.path.toLowerCase()) ?? 0) + (n.children ?? []).reduce((s, c) => s + total(c), 0)
    totals.set(n, v)
    return v
  }
  nodes.forEach(total)
  const q = (opt.query ?? '').trim().toLowerCase()
  const hits = (n: CategoryNode) => q !== '' && n.name.toLowerCase().includes(q)
  let all = 0
  let emptyCount = 0
  let matches = 0
  const walk = (ns: CategoryNode[]) =>
    ns.forEach((n) => {
      all++
      if (totals.get(n) === 0) emptyCount++
      if (hits(n)) matches++
      walk(n.children ?? [])
    })
  walk(nodes)
  // In a search, a category shows when it or one below it matches.
  const keeps = new Map<CategoryNode, boolean>()
  const keep = (n: CategoryNode): boolean => {
    const v = (n.children ?? []).map(keep).some(Boolean) || hits(n)
    keeps.set(n, v)
    return v
  }
  if (q) nodes.forEach(keep)

  const hide = !q && !!opt.hideEmpty
  const row = (n: CategoryNode, depth: number, isOpen: boolean, kids: CategoryNode[], name = n.name): TreeRow => ({
    key: treeKey(n.path), path: n.path, name, depth, count: totals.get(n) ?? 0, open: isOpen,
    parent: kids.length > 0, match: hits(n),
  })
  const rows: TreeRow[] = []
  // free: below a match, the tree as usual; else only what the search keeps.
  const add = (ns: CategoryNode[], depth: number, free: boolean, out: TreeRow[]) => {
    for (const n of ns) {
      if (q && !free && !keeps.get(n)) continue
      if (hide && totals.get(n) === 0) continue
      const below = free || hits(n) || !q
      const kids = (n.children ?? []).filter((c) => (below || keeps.get(c)) && !(hide && totals.get(c) === 0))
      // a level above a match opens to show it
      const isOpen = kids.length > 0 && (open.has(treeKey(n.path)) || (q !== '' && !below))
      out.push(row(n, depth, isOpen, kids))
      if (isOpen) add(n.children ?? [], depth + 1, below && q !== '' ? true : free, out)
    }
  }
  add(nodes, 0, false, rows)

  const empties: TreeRow[] = []
  if (hide && opt.showEmpties) {
    // the highest empty categories, each by its whole path, then below it as usual
    const top = (ns: CategoryNode[]) =>
      ns.forEach((n) => {
        if (totals.get(n) !== 0) return top(n.children ?? [])
        const kids = n.children ?? []
        const isOpen = kids.length > 0 && open.has(treeKey(n.path))
        empties.push(row(n, 0, isOpen, kids, n.path))
        if (isOpen) addEmpty(kids, 1)
      })
    const addEmpty = (ns: CategoryNode[], depth: number) =>
      ns.forEach((n) => {
        const kids = n.children ?? []
        const isOpen = kids.length > 0 && open.has(treeKey(n.path))
        empties.push(row(n, depth, isOpen, kids))
        if (isOpen) addEmpty(kids, depth + 1)
      })
    top(nodes)
  }
  return { rows, empties, emptyCount, matches, all }
}

/** inMatches are the items whose category is a matching one or below it, in the order given. */
export function inMatches(items: ItemSummary[], rows: TreeRow[]): ItemSummary[] {
  const paths = rows.filter((r) => r.match).map((r) => r.path)
  if (!paths.length) return []
  return items.filter((it) => it.category && paths.some((p) => under(it.category!, p)))
}

/** A piece of a level, marked when it is the search. */
export interface Mark {
  text: string
  hit: boolean
}

/** marks cuts a name at each occurrence of q, case ignored. */
export function marks(name: string, q: string): Mark[] {
  const needle = q.trim().toLowerCase()
  if (!needle) return [{ text: name, hit: false }]
  const out: Mark[] = []
  const low = name.toLowerCase()
  let i = 0
  for (let j = low.indexOf(needle); j >= 0; j = low.indexOf(needle, i)) {
    if (j > i) out.push({ text: name.slice(i, j), hit: false })
    out.push({ text: name.slice(j, j + needle.length), hit: true })
    i = j + needle.length
  }
  if (i < name.length) out.push({ text: name.slice(i), hit: false })
  return out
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
