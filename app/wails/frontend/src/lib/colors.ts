// The redesign's colours (decision 0098). app.css holds the values, light
// and dark; this module only names them, so a component writes
// var(--c-blue) and the theme picks the shade.

/** The palette: notebooks, calendars and task lists without a colour of
 * their own get one of these, and each item type has one. */
export const paletteNames = ['green', 'blue', 'orange', 'purple', 'red', 'teal', 'pink', 'yellow'] as const
export type PaletteName = (typeof paletteNames)[number]

/** paletteHex is the palette in light-theme hex: the presets a collection's
 * colour picker offers, since its colour is stored as #RRGGBB (and synced
 * to CalDAV and CardDAV clients that know no theme). Keep it in step with
 * app.css. */
export const paletteHex: Record<PaletteName, string> = {
  green: '#2e6b53',
  blue: '#4a72b0',
  orange: '#b06a2e',
  purple: '#8a5bb0',
  red: '#b4413a',
  teal: '#2f7f86',
  pink: '#b04a7c',
  yellow: '#a7861c',
}

/** paletteVar is the CSS colour of a palette name: var(--c-blue). */
export const paletteVar = (name: PaletteName) => `var(--c-${name})`

/** The colour of each item type and DAV kind: its icon and its chip. */
const typeColors: Record<string, PaletteName> = {
  memo: 'purple',
  note: 'blue',
  project: 'green',
  idea: 'orange',
  article: 'teal',
  page: 'blue',
  news: 'yellow',
  work: 'purple',
  gallery: 'green',
  bookmark: 'red',
  feed: 'orange',
  board: 'pink',
  task: 'green',
  event: 'blue',
  journal: 'yellow',
  contact: 'teal',
}

/** typeColor is the palette colour of an item type or DAV kind; an
 * unknown kind is grey. */
export function typeColor(type: string): string {
  const name = typeColors[type]
  return name ? paletteVar(name) : 'var(--fg-muted)'
}

/** slugIndex is a palette index picked from a slug: the same on every
 * device and across restarts. */
function slugIndex(slug: string): number {
  let h = 0
  for (const ch of slug) h = (h * 31 + (ch.codePointAt(0) ?? 0)) >>> 0
  return h % paletteNames.length
}

/** defaultColor is the palette colour of a collection that has none of
 * its own, taken alone (collectionColors spreads a whole list). */
export function defaultColor(slug: string): string {
  return paletteVar(paletteNames[slugIndex(slug)])
}

/** A collection's colour as CalDAV writes it: #RRGGBB or #RRGGBBAA. */
const hexColor = /^#(?:[0-9a-f]{3}|[0-9a-f]{6}|[0-9a-f]{8})$/i

/** ownColor is a collection's own colour when it is valid, the alpha of
 * #RRGGBBAA dropped (a dot is never see-through); else "". */
function ownColor(color?: string): string {
  const own = (color ?? '').trim()
  if (!hexColor.test(own)) return ''
  return own.length === 9 ? own.slice(0, 7) : own
}

/** collectionColor is the colour to show for one collection: its own, or
 * its default. */
export function collectionColor(c: { slug: string; color?: string }): string {
  return ownColor(c.color) || defaultColor(c.slug)
}

export interface Colored {
  id: string // a ULID: sorts by creation
  slug: string
  color?: string
}

/** collectionColors gives each collection of a list the colour to show,
 * by ID: its own, or a palette colour. Without colours of their own, the
 * collections take palette colours in the order they were made, each its
 * slug's colour or, when an older one has it, the next free one; so the
 * first eight never share one, and adding a collection changes no other's
 * colour. */
export function collectionColors(cs: Colored[]): Map<string, string> {
  const out = new Map<string, string>()
  const used = new Set<number>()
  for (const c of [...cs].sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0))) {
    const own = ownColor(c.color)
    if (own) {
      out.set(c.id, own)
      continue
    }
    if (used.size === paletteNames.length) used.clear()
    let i = slugIndex(c.slug)
    while (used.has(i)) i = (i + 1) % paletteNames.length
    used.add(i)
    out.set(c.id, paletteVar(paletteNames[i]))
  }
  return out
}
