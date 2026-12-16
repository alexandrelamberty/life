// Selecting events, tasks and contacts and moving them to another collection
// (decision 0079): Ctrl+click (⌘ on macOS) adds or removes one, Shift+click
// a range, and what is dragged is the selection when the row dragged is in
// it. Pure, so the screens share it and it is tested here.
import { t } from './i18n.svelte'

export type MoveKind = 'event' | 'task' | 'contact' | 'item' | 'file' // item: notes, projects, articles to a category (decision 0082); file: Files (decision 0086)

/** moveType is the MIME type a drag of objects of kind carries: the kind is
 *  in the type, since a drop target only sees the types while dragging. */
export function moveType(kind: MoveKind): string {
  return `application/x-life-move-${kind}`
}

export interface MoveDrag {
  kind: MoveKind
  ids: string[]
}

/** moveData is what a drag of these objects carries. */
export function moveData(kind: MoveKind, ids: string[]): string {
  return JSON.stringify({ kind, ids })
}

/** readMove reads a drag of objects of kind, or null for anything else. */
export function readMove(data: string, kind: MoveKind): MoveDrag | null {
  try {
    const v = JSON.parse(data)
    if (v?.kind !== kind || !Array.isArray(v.ids)) return null
    const ids = (v.ids as unknown[]).filter((x): x is string => typeof x === 'string' && x !== '')
    return ids.length ? { kind, ids: [...new Set(ids)] } : null
  } catch {
    return null
  }
}

/** A selection: the IDs in the order they were picked, and the anchor a
 *  Shift+click extends from. */
export interface Selection {
  ids: string[]
  anchor: string
}

export const none: Selection = { ids: [], anchor: '' }

/** Mods are the keys held during a click. */
export interface Mods {
  toggle: boolean // Ctrl or ⌘
  range: boolean // Shift
}

/** mods reads the keys of a click. */
export function mods(e: { ctrlKey: boolean; metaKey: boolean; shiftKey: boolean }): Mods {
  return { toggle: e.ctrlKey || e.metaKey, range: e.shiftKey }
}

/** selecting says whether a click selects rather than opens. */
export function selecting(m: Mods): boolean {
  return m.toggle || m.range
}

/**
 * select applies a click on id to the selection. order is the IDs as the
 * screen lists them, for ranges. Toggle adds or removes id; range selects
 * from the anchor to id (added to what was selected when toggle is held
 * too); with neither the selection is id alone.
 */
export function select(sel: Selection, id: string, order: string[], m: Mods): Selection {
  if (m.range && sel.anchor && order.includes(sel.anchor) && order.includes(id)) {
    const a = order.indexOf(sel.anchor)
    const b = order.indexOf(id)
    const span = order.slice(Math.min(a, b), Math.max(a, b) + 1)
    const base = m.toggle ? sel.ids.filter((x) => !span.includes(x)) : []
    return { ids: [...base, ...span], anchor: sel.anchor }
  }
  if (m.toggle || m.range) {
    return sel.ids.includes(id) ? { ids: sel.ids.filter((x) => x !== id), anchor: id } : { ids: [...sel.ids, id], anchor: id }
  }
  return { ids: [id], anchor: id }
}

/** dragged is what dragging id moves: the selection when id is in it,
 *  else id alone. */
export function dragged(sel: Selection, id: string): string[] {
  return sel.ids.includes(id) ? [...sel.ids] : [id]
}

/** kept drops from the selection the IDs no longer shown. */
export function kept(sel: Selection, shown: string[]): Selection {
  const ids = sel.ids.filter((x) => shown.includes(x))
  if (ids.length === sel.ids.length) return sel
  return { ids, anchor: ids.includes(sel.anchor) ? sel.anchor : '' }
}

/** moveMessage is the notice after a move of asked objects, n of which
 *  moved (the rest were already there). */
export function moveMessage(n: number, asked: number, to: string): string {
  if (n === 0) return asked === 1 ? t('move.already_one', { to }) : t('move.already_all', { to })
  return n < asked ? t('move.moved_some', { n, to, rest: asked - n }) : t('move.moved', { n, to })
}
