// The command palette (decision 0048): matching and ranking commands, and
// the list of recently used ones. Plain functions, tested on their own.
import { t } from './i18n.svelte'
import { fold } from './quicklist'

/**
 * fuzzy scores how well query matches text: 0 when its letters (spaces
 * ignored) do not all appear in text in order, else more for letters at
 * the start of a word, letters in a row, and the whole query as a
 * substring, most at a word start. "nn" matches "New note", "cal w" "Calendar: week".
 */
export function fuzzy(query: string, text: string): number {
  const q = fold(query).replace(/\s+/g, '')
  const t = fold(text)
  if (!q) return 1
  let score = 0
  let from = 0
  let last = -2
  for (const ch of q) {
    // The next occurrence, preferring one at a word start before the
    // following plain occurrence would be taken.
    let at = -1
    for (let i = from; i < t.length; i++) {
      if (t[i] !== ch) continue
      if (at < 0) at = i
      if (i === last + 1) {
        at = i
        break
      }
      if (wordStart(t, i)) {
        if (at === i || !wordStart(t, at)) at = i
        break
      }
    }
    if (at < 0) return 0
    score += 1
    if (wordStart(t, at)) score += 5
    if (at === last + 1) score += 2
    last = at
    from = at + 1
  }
  // The query as written, at a word start (more) or inside a word.
  const whole = fold(query).trim()
  const i = t.indexOf(whole)
  if (i >= 0) score += wordStart(t, i) ? 10 : 4
  return score
}

function wordStart(t: string, i: number): boolean {
  return i === 0 || !/[\p{L}\p{N}]/u.test(t[i - 1])
}

/** The fields of a command the palette matches and ranks. */
export interface Rankable {
  id: string
  title: string
  group: string
  keywords?: string
}

/**
 * score is a command's best match: its title, its group and title, or
 * (less) its keywords, alone or after its group ("new item").
 */
export function score(query: string, c: Rankable): number {
  const kw = c.keywords ? 0.8 * Math.max(fuzzy(query, c.keywords), fuzzy(query, `${c.group} ${c.keywords}`)) : 0
  return Math.max(fuzzy(query, c.title), fuzzy(query, `${c.group} ${c.title}`), kw)
}

/**
 * rank orders commands for query: the matching ones, best first, ties by
 * recent use, then by their order. A match needs two points per letter
 * typed, so letters scattered over a long name do not count. An empty query
 * lists all of them, the recently used first.
 */
export function rank<T extends Rankable>(commands: T[], query: string, recent: string[]): T[] {
  const used = (c: T) => {
    const i = recent.indexOf(c.id)
    return i < 0 ? Infinity : i
  }
  const min = 2 * query.replace(/\s+/g, '').length
  const rows = commands.map((c, order) => ({ c, order, s: query.trim() ? score(query, c) : 1, u: used(c) }))
  return rows
    .filter((r) => r.s > 0 && r.s >= min)
    .sort((a, b) => b.s - a.s || a.u - b.u || a.order - b.order)
    .map((r) => r.c)
}

/** used puts id first in the recent list, at most max long. */
export function used(recent: string[], id: string, max = 8): string[] {
  return [id, ...recent.filter((x) => x !== id)].slice(0, max)
}

/**
 * parseQuery splits the palette's text: ">" first means commands only
 * (the rest is the query); otherwise commands and search share it.
 */
export function parseQuery(text: string): { commandsOnly: boolean; query: string } {
  const t = text.trimStart()
  return t.startsWith('>') ? { commandsOnly: true, query: t.slice(1).trim() } : { commandsOnly: false, query: text.trim() }
}

/** Where a search result opens: this window, the quick viewer, or Life's main window. */
export type Target = 'here' | 'viewer' | 'main'

/**
 * target says where the palette opens a search result (decisions 0048,
 * 0062). In the palette window an item opens in the quick viewer, Ctrl in
 * Life, and everything else in Life. In the main window an item opens
 * where palette_open says ("here" or "viewer"), Shift the other way;
 * everything else here, and on the phone everything here (no viewer).
 */
export function target(o: { quick: boolean; desktop: boolean; item: boolean; prefer: string; shift: boolean; ctrl: boolean }): Target {
  if (o.quick) return o.item && !o.ctrl ? 'viewer' : 'main'
  if (!o.desktop || !o.item) return 'here'
  const viewer = (o.prefer === 'viewer') !== o.shift
  return viewer ? 'viewer' : 'here'
}

/** An application of the Linux desktop (decision 0096), as AppsService.List gives it. */
export interface DesktopApp {
  id: string
  name: string
  generic_name?: string
  comment?: string
  keywords?: string[] | null
}

/** An application as the palette ranks it: its group is "App", its id "app:" and the desktop file ID. */
export interface AppEntry extends Rankable {
  app: DesktopApp
}

/**
 * appEntries makes applications rankable: found by name, else by generic name
 * and keywords. Not by comment: letters scattered over a sentence match too much.
 */
export function appEntries(apps: DesktopApp[]): AppEntry[] {
  return apps.map((a) => ({
    id: 'app:' + a.id,
    title: a.name,
    group: t('commands.group.app'),
    keywords: [a.generic_name, ...(a.keywords ?? [])].filter(Boolean).join(' '),
    app: a,
  }))
}

/** appsShown is how many applications the palette lists at most. */
export const appsShown = 5
