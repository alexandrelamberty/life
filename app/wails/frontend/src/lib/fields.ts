// Choices the properties panel offers (core/model; the service validates).
import { t, tx } from './i18n.svelte'
import { isWebType, webTypes } from './route'

const status: Record<string, string[]> = {
  project: ['planned', 'active', 'paused', 'done', 'cancelled'],
  idea: ['seed', 'growing', 'ready', 'done', 'dropped'],
  bookmark: ['unread', 'reading', 'read'], // the list's filter: read_status (decision 0112)
}
// A website item is a draft or published; a later publish date schedules it (decision 0127).
for (const ty of webTypes) status[ty] = ['draft', 'published']

/** webStatuses are a website item's states as the lists filter them (decision 0127). */
export const webStatuses = ['draft', 'scheduled', 'published']

// Fields with fixed values besides status. "" is a value the user can pick:
// a plain bookmark has no reading state.
const fixed: Record<string, Record<string, string[]>> = {
  bookmark: { read_status: ['', 'unread', 'reading', 'read'] },
  feed: { kind: ['rss', 'atom', 'json', 'youtube'] },
  page: { menu: ['', 'true', 'false'] }, // in the site's main menu (decision 0129)
}

// i18n: status.*
/** statusName is a status value as the lists and the properties panel show it. */
export const statusName = (v: string) => tx(`status.${v}`, undefined, v)

/**
 * filterStatuses are the states a type's list filters by: a website type's
 * draft, scheduled and published; else the status field's values.
 */
export function filterStatuses(type: string): string[] | null {
  if (isWebType(type)) return webStatuses
  return status[type] ?? null
}

/** choices lists the values of a field of an item type, or null for free text. */
export function choices(type: string, field: string): string[] | null {
  if (field === 'status') return status[type] ?? null
  return fixed[type]?.[field] ?? null
}

/** setExpr is the `life <type> set` expression for a value; "" clears the field. */
export function setExpr(field: string, value: string): string {
  return `${field}=${value.trim()}`
}

/** tagList splits what the user typed into tags. */
export function tagList(text: string): string[] {
  return text
    .split(/[,\s]+/)
    .map((t) => t.replace(/^#/, '').trim())
    .filter(Boolean)
}

/**
 * shortURL is a URL as a list field shows it (decision 0065): host and path,
 * without the scheme, "www." or a trailing slash; the whole text if it is
 * not a URL.
 */
export function shortURL(u: string): string {
  try {
    const x = new URL(u)
    const path = (x.pathname + x.search + x.hash).replace(/\/$/, '')
    return x.host.replace(/^www\./, '') + path
  } catch {
    return u
  }
}

/** Labels of the list fields, which the properties column edits one URL at a time. */
export const listLabels: Record<string, { add: () => string; placeholder: string }> = {
  sources: { add: () => t('props.sources.add'), placeholder: 'https://git.example.org/me/project' },
  websites: { add: () => t('props.websites.add'), placeholder: 'https://example.org' },
}

// i18n: field.*
/** fieldName is a field's name as the properties panel shows it. */
export const fieldName = (name: string) => tx(`field.${name}`, undefined, name)

/** fieldLabel is a field's name as a label of the Details grid: capitalised, URL in capitals. */
export function fieldLabel(name: string): string {
  const s = fieldName(name)
  if (s.toLowerCase() === 'url') return 'URL'
  return s.charAt(0).toLocaleUpperCase() + s.slice(1)
}
