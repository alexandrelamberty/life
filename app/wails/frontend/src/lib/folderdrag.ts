// Dragging a folder (a category) of the Feeds and Bookmarks trees onto
// another one, or to the top level (decision 0130). The kind is in the drag's
// type and the folder in its data; what is dragged is kept here as well, as
// the data can only be read on drop.
import { dropTarget } from './categorytree'

export type FolderKind = 'feed' | 'bookmark'

/** folderType is the MIME type a folder of kind is dragged with. */
export const folderType = (kind: FolderKind) => `application/x-life-${kind}-folder`

let from = ''

/** startFolder begins the drag of a folder. */
export function startFolder(e: DragEvent, kind: FolderKind, path: string) {
  if (!e.dataTransfer) return
  from = path
  e.dataTransfer.setData(folderType(kind), path)
  e.dataTransfer.effectAllowed = 'move'
}

/** draggedFolder is the folder of the last drag started. */
export const draggedFolder = () => from

/** isFolder says whether a drag carries a folder of kind. */
export function isFolder(e: DragEvent, kind: FolderKind): boolean {
  return !!e.dataTransfer?.types.includes(folderType(kind))
}

/** overFolder says whether the folder dragged can go into folder onto ('' = the top level), and takes the drag when it can. */
export function overFolder(e: DragEvent, kind: FolderKind, onto: string): boolean {
  if (!e.dataTransfer || !isFolder(e, kind) || dropTarget(from, onto) === null) return false
  e.preventDefault()
  e.dataTransfer.dropEffect = 'move'
  return true
}

/** droppedFolder is the move a drop on folder onto asks for, or null when it changes nothing. */
export function droppedFolder(e: DragEvent, kind: FolderKind, onto: string): { from: string; to: string } | null {
  const path = e.dataTransfer?.getData(folderType(kind)) ?? ''
  if (!path) return null
  e.preventDefault()
  const to = dropTarget(path, onto)
  return to === null ? null : { from: path, to }
}

/** movedPath is where folder path is after from moved to to. */
export function movedPath(path: string, moved: string, to: string): string {
  const p = path.toLowerCase()
  const f = moved.toLowerCase()
  return p === f || p.startsWith(f + ' / ') ? to + path.slice(moved.length) : path
}
