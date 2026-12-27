// What is dragged onto a tree (decision 0138), from the tree itself or from
// a list beside it: items of a kind, or one folder with all below it. The
// kind is in the drag's type. What is dragged is kept here, as its data can
// only be read on drop; a drag from another window is not taken.

import { dropTarget } from './categorytree'

export interface TreeDrag {
  kind: string // 'feed', 'bookmark', 'note', 'file'…: a tree takes its own
  ids: string[] // the items, or for files their paths
  folder?: string // the folder dragged, instead of items
  share?: string // files: the share they are on
}

/** Where a drop on a tree's empty space goes: the row key Tree.svelte lights up for it. */
export const TOP = '\0top'

const typeOf = (kind: string) => `application/x-life-tree-${kind}`

let current: TreeDrag | null = null

/** startDrag begins a drag; what may take it asks draggedOver. */
export function startDrag(e: DragEvent, d: TreeDrag) {
  if (!e.dataTransfer) return
  current = d
  e.dataTransfer.setData(typeOf(d.kind), JSON.stringify(d))
  e.dataTransfer.effectAllowed = 'move'
}

/** draggedOver is what a drag event carries, or null when it is not one startDrag began. */
export function draggedOver(e: DragEvent): TreeDrag | null {
  return current && e.dataTransfer?.types.includes(typeOf(current.kind)) ? current : null
}

/** folderMove is the move of folder d dropped on folder onto ('' = the top level), or null when it changes nothing or is not allowed. */
export function folderMove(d: TreeDrag, onto: string): { from: string; to: string } | null {
  if (!d.folder) return null
  const to = dropTarget(d.folder, onto)
  return to === null ? null : { from: d.folder, to }
}

/** movedPath is where folder path is after from moved to to. */
export function movedPath(path: string, moved: string, to: string): string {
  const p = path.toLowerCase()
  const f = moved.toLowerCase()
  return p === f || p.startsWith(f + ' / ') ? to + path.slice(moved.length) : path
}
