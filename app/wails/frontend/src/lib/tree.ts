// What every tree of the app shares (decision 0131): the rows Tree.svelte
// draws, flat and in order, and the arrow keys. Each screen turns its own
// data into rows. Pure, tested.

/** A row of a tree: the part Tree.svelte needs. */
export interface TreeRow {
  key: string // unique in the tree
  name: string
  depth: number
  parent: boolean // has rows below it when open
  open: boolean
  note?: boolean // a line of text (reading, hidden, empties), drawn by the screen's note snippet: no focus, no drop
}

/** What a key does in the tree: the row to focus, or a row to open or close. */
export type TreeMove = { focus: string } | { toggle: string; open: boolean } | null

/**
 * treeMove is what an arrow, Home or End does on row current (a key; ''
 * when none): up and down move, Right opens a closed row or goes into
 * an open one, Left closes an open one or goes to the one above.
 */
export function treeMove(all: TreeRow[], current: string, key: string): TreeMove {
  const rows = all.filter((r) => !r.note)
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
      if (r.parent && r.open) return { toggle: r.key, open: false }
      for (let j = i - 1; j >= 0; j--) if (rows[j].depth < r.depth) return { focus: rows[j].key }
      return null
  }
  return null
}
