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

/** A column of the Shopping screen (decision 0124): a list, what is left to buy on it, what was bought since the week began. */
export interface ShoppingColumn<L, T> {
  list: L
  open: T[]
  bought: T[]
}

type ShopTask = { list: string; summary: string; done: boolean; status?: string; completed?: string }

/**
 * shoppingColumns puts the tasks of the shopping lists in their list's
 * column, in the lists' order: open ones by name, bought ones (completed
 * at or after since) newest first. Cancelled tasks and older purchases
 * are left out.
 */
export function shoppingColumns<L extends { slug: string }, T extends ShopTask>(lists: L[], tasks: T[], since: Date, locale?: string): ShoppingColumn<L, T>[] {
  const from = since.getTime()
  return lists.map((list) => {
    const mine = tasks.filter((x) => x.list === list.slug && x.status !== 'CANCELLED')
    return {
      list,
      open: mine.filter((x) => !x.done).sort((a, b) => a.summary.localeCompare(b.summary, locale, { sensitivity: 'base' })),
      bought: mine
        .filter((x) => x.done && x.completed && Date.parse(x.completed) >= from)
        .sort((a, b) => Date.parse(b.completed ?? '') - Date.parse(a.completed ?? '')),
    }
  })
}
