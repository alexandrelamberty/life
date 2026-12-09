// The task board (decision 0043): one column per task list this device
// chose (Settings → Tasks), tasks dragged between them to move them.

import type { Collection, Task } from './api'

export interface Column {
  list: Collection
  tasks: Task[]
}

/** columns puts each task in its list's column, keeping the tasks' order;
 *  tasks of lists not shown are left out. */
export function columns(lists: Collection[], tasks: Task[]): Column[] {
  const out = lists.map((list) => ({ list, tasks: [] as Task[] }))
  const bySlug = new Map(out.map((c) => [c.list.slug, c]))
  for (const t of tasks) bySlug.get(t.list)?.tasks.push(t)
  return out
}

/** The MIME type a dragged task carries: its ID and its list. */
export const taskDragType = 'application/x-life-task'

export interface Dragged {
  id: string
  list: string
}

/** dragData is what a dragged task carries. */
export function dragData(t: Task): string {
  return JSON.stringify({ id: t.id, list: t.list })
}

/** dropped reads a dragged task, or null for anything else. */
export function dropped(data: string): Dragged | null {
  try {
    const v = JSON.parse(data)
    return typeof v?.id === 'string' && typeof v?.list === 'string' && v.id ? { id: v.id, list: v.list } : null
  } catch {
    return null
  }
}

/** A task list in Settings → Tasks: shown as a column or not. */
export interface ColumnChoice {
  list: Collection
  on: boolean
}

/** choices lists every task list for Settings → Tasks: the columns shown,
 *  in their order, then the others by name. */
export function choices(all: Collection[], shown: Collection[]): ColumnChoice[] {
  const ids = new Set(shown.map((c) => c.id))
  const rest = all.filter((c) => !ids.has(c.id)).sort((a, b) => a.name.localeCompare(b.name))
  return [...shown.map((list) => ({ list, on: true })), ...rest.map((list) => ({ list, on: false }))]
}

/** moved returns the choices with the one at i moved by delta (−1 up,
 *  +1 down); out of range leaves them as they are. */
export function moved<T>(xs: T[], i: number, delta: number): T[] {
  const j = i + delta
  if (i < 0 || i >= xs.length || j < 0 || j >= xs.length) return xs
  const out = xs.slice()
  ;[out[i], out[j]] = [out[j], out[i]]
  return out
}

/** chosenIDs is what SetColumns stores: the lists turned on, in order. */
export function chosenIDs(cs: ColumnChoice[]): string[] {
  return cs.filter((c) => c.on).map((c) => c.list.id)
}
