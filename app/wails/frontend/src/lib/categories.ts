// Categories of notes, projects and articles (decisions 0041, 0080): levels separated by " / ".

import { t } from './i18n.svelte'
import type { Category } from './api'

/** An option of the category filter: a category or a level above one. */
export interface CategoryOption {
  name: string // the full category, "Software Engineering / Tools"
  label: string // its last level, "Tools"
  depth: number // 0 for a top level
  count: number // items in it and its lower levels
}

/**
 * categoryOptions lists every category and every level above one, as a
 * tree in order: a parent before its children, siblings sorted case
 * ignored; each counts the notes under it.
 */
export function categoryOptions(cats: Category[]): CategoryOption[] {
  const byKey = new Map<string, CategoryOption>()
  for (const c of cats) {
    const levels = c.name.split(' / ')
    for (let i = 0; i < levels.length; i++) {
      const name = levels.slice(0, i + 1).join(' / ')
      const key = name.toLowerCase()
      const o = byKey.get(key) ?? { name, label: levels[i], depth: i, count: 0 }
      o.count += c.count
      byKey.set(key, o)
    }
  }
  return [...byKey.values()].sort((a, b) => {
    const x = a.name.toLowerCase().split(' / ')
    const y = b.name.toLowerCase().split(' / ')
    for (let i = 0; i < Math.min(x.length, y.length); i++) {
      if (x[i] !== y[i]) return x[i] < y[i] ? -1 : 1
    }
    return x.length - y.length
  })
}

/** categorized says whether items of a type have a category: notes
 *  (decision 0041), projects and articles (decision 0080), bookmarks and
 *  feeds (decision 0112), work (decision 0131). */
export function categorized(type: string): boolean {
  return ['note', 'project', 'article', 'work', 'bookmark', 'feed'].includes(type)
}

/** normalizeCategory writes a category as the server stores it: levels
 *  split on "/", trimmed, inner spaces collapsed, empty levels dropped,
 *  joined with " / " (model.NormalizeCategory). */
export function normalizeCategory(s: string): string {
  return s
    .split('/')
    .map((l) => l.trim().split(/\s+/).filter(Boolean).join(' '))
    .filter((l) => l !== '')
    .join(' / ')
}

/** categoryProblem says what is wrong with a category typed, or ''. */
export function categoryProblem(s: string): string {
  const c = normalizeCategory(s)
  // eslint-disable-next-line no-control-regex
  if (/[\u0000-\u001f\u007f-\u009f]/.test(c)) return t('categories.control')
  if (new TextEncoder().encode(c).length > 200) return t('categories.too_long')
  return ''
}

/** categoryChoices are the categories that hold what is typed (case
 *  ignored; all when nothing is), and the new one it would make: '' when
 *  it exists already. */
export function categoryChoices(options: CategoryOption[], typed: string): { shown: CategoryOption[]; create: string } {
  const want = normalizeCategory(typed)
  const q = want.toLowerCase()
  if (!q) return { shown: options, create: '' }
  return {
    shown: options.filter((o) => o.name.toLowerCase().includes(q)),
    create: options.some((o) => o.name.toLowerCase() === q) ? '' : want,
  }
}
