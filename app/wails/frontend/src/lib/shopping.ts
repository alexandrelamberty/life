// Shopping lists on Today (decision 0066): which list's tab is open.

/** tabKey is where the open tab is kept on this device. */
export const tabKey = 'life.today.shopping'

/**
 * openTab is the slug of the list whose tab shows: the one last opened if
 * it is still a shopping list, else the first; "" when there are none.
 */
export function openTab(lists: { slug: string }[], last: string | null | undefined): string {
  if (last && lists.some((l) => l.slug === last)) return last
  return lists[0]?.slug ?? ''
}
