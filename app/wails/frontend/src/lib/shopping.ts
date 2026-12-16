// Shopping lists on Today (decision 0066): which list shows. Since v0.9
// (phase C) the lists show together, merged, unless one is picked.

/** tabKey is where the list shown is kept on this device. */
export const tabKey = 'life.today.shopping'

/** allLists is the choice that shows every shopping list together. */
export const allLists = '*'

/**
 * openTab is what shows: the choice last made if it still exists (a list's
 * slug, or allLists when there are several lists), else allLists with
 * several lists, the only list with one, "" with none.
 */
export function openTab(lists: { slug: string }[], last: string | null | undefined): string {
  if (last === allLists && lists.length > 1) return allLists
  if (last && lists.some((l) => l.slug === last)) return last
  if (lists.length > 1) return allLists
  return lists[0]?.slug ?? ''
}
