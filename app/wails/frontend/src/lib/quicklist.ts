// The quick list window (decision 0047): filtering and moving the selection,
// kept apart from the screen so they can be tested.

/** The fields of a list row the filter looks in. */
export interface Searchable {
  title: string
  excerpt: string
  tags: string[] | null
  category?: string
}

/** fold lowercases and drops accents, so "ete" finds "Été". */
export function fold(s: string): string {
  return s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
}

/**
 * filterItems keeps the items that hold every word of query in their title,
 * excerpt, tags or category, in their order. An empty query keeps them all.
 */
export function filterItems<T extends Searchable>(items: T[], query: string): T[] {
  const words = fold(query).split(/\s+/).filter(Boolean)
  if (!words.length) return items
  return items.filter((it) => {
    const text = fold([it.title, it.excerpt, it.category ?? '', ...(it.tags ?? []).map((t) => '#' + t)].join('\n'))
    return words.every((w) => text.includes(w))
  })
}

/**
 * step moves a selection index by delta in a list of n rows, stopping at
 * the ends; -1 when the list is empty. From no selection (-1) a step down
 * selects the first row, a step up the last.
 */
export function step(i: number, delta: number, n: number): number {
  if (n <= 0) return -1
  if (i < 0 || i >= n) return delta > 0 ? 0 : n - 1
  return Math.max(0, Math.min(n - 1, i + delta))
}

/**
 * windowTitle is a quick window's title for the window manager (its bar,
 * Alt+Tab): what it shows first, then "Life". A long text (a memo is its
 * text) is cut at a word, on its first line.
 */
export function windowTitle(what: string, max = 60): string {
  let t = (what.split('\n')[0] ?? '').replace(/\s+/g, ' ').trim()
  if (t.length > max) {
    const cut = t.slice(0, max)
    const sp = cut.lastIndexOf(' ')
    t = (sp > max / 2 ? cut.slice(0, sp) : cut).trimEnd() + '…'
  }
  return t ? `${t} — Life` : 'Life'
}

/**
 * onShown calls fn each time Go shows this small window again (the event
 * life:shown, quick_desktop.go), so that its page starts afresh. It returns
 * the function that stops it, for onMount.
 */
export function onShown(fn: () => void): () => void {
  addEventListener('life:shown', fn)
  return () => removeEventListener('life:shown', fn)
}
