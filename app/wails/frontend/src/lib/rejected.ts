// The changes the server rejected, grouped (decision 0121): one line per
// kind of object and error, so 3,000 bookmarks refused by an older server
// are one line, not 3,000.

export interface RejectedLike {
  entity: string
  id: string
  error: string
}

export interface RejectedGroup {
  entity: string
  error: string
  ids: string[]
}

/** groupRejected groups rejected changes by entity and error, the largest group first, keeping each group's order. */
export function groupRejected(list: RejectedLike[] | null | undefined): RejectedGroup[] {
  const groups = new Map<string, RejectedGroup>()
  for (const r of list ?? []) {
    const key = r.entity + '\u0000' + r.error
    let g = groups.get(key)
    if (!g) {
      g = { entity: r.entity, error: r.error, ids: [] }
      groups.set(key, g)
    }
    g.ids.push(r.id)
  }
  return [...groups.values()].sort((a, b) => b.ids.length - a.ids.length)
}
