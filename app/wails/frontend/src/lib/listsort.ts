// The order of an item list (decision 0061): the sort and "pinned on top",
// in the list's address (?sort=, ?pinned=top) and remembered per item type
// on this device, so a list opened again keeps the order last chosen.

/** The orders store.ItemSorts takes, as the menu shows them; the first is the default. */
export const sorts = [
  ['updated', 'Updated, newest first'],
  ['updated-asc', 'Updated, oldest first'],
  ['created', 'Created, newest first'],
  ['created-asc', 'Created, oldest first'],
  ['title', 'Title, A to Z'],
  ['title-desc', 'Title, Z to A'],
] as const

export type Sort = (typeof sorts)[number][0]

export interface Order {
  sort: Sort
  pinnedFirst: boolean
}

export const defaultOrder: Order = { sort: 'updated', pinnedFirst: false }

export function isSort(s: string): s is Sort {
  return sorts.some(([v]) => v === s)
}

/** storageKey is where a type's order is kept ("" = All items). */
export function storageKey(type: string): string {
  return `life.list.${type || 'all'}.order`
}

/** parseStored reads a stored order; anything unknown falls back to the default. */
export function parseStored(raw: string | null | undefined): Order {
  if (!raw) return { ...defaultOrder }
  try {
    const v = JSON.parse(raw)
    return {
      sort: typeof v?.sort === 'string' && isSort(v.sort) ? v.sort : defaultOrder.sort,
      pinnedFirst: v?.pinnedFirst === true,
    }
  } catch {
    return { ...defaultOrder }
  }
}

/**
 * orderOf is the order a list shows: the address's when it has one (a link
 * or the back button), else the stored one. ?pinned=top or ?pinned=off
 * overrides the stored "pinned on top" either way.
 */
export function orderOf(query: Record<string, string>, stored: Order): Order {
  const sort = query.sort && isSort(query.sort) ? query.sort : stored.sort
  const pinnedFirst = query.pinned === 'top' ? true : query.pinned === 'off' ? false : stored.pinnedFirst
  return { sort, pinnedFirst }
}
