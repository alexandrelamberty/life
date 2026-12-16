// Choices the properties panel offers (core/model; the service validates).
import { t, tx } from './i18n.svelte'

const status: Record<string, string[]> = {
  project: ['planned', 'active', 'paused', 'done', 'cancelled'],
  idea: ['seed', 'growing', 'ready', 'done', 'dropped'],
  article: ['unread', 'reading', 'read'],
}

// i18n: status.*
/** statusName is a status value as the lists and the properties panel show it. */
export const statusName = (v: string) => tx(`status.${v}`, undefined, v)

/** choices lists the values of a field of an item type, or null for free text. */
export function choices(type: string, field: string): string[] | null {
  if (field === 'status') return status[type] ?? null
  return null
}

/** Fields shown above the item's text, with type and notebook; the rest go in the side panel. */
export const topFields = ['status']

/** splitFields puts an item's fields above the text or in the side panel. */
export function splitFields<T extends { name: string }>(fields: T[]): { top: T[]; side: T[] } {
  return {
    top: fields.filter((f) => topFields.includes(f.name)),
    side: fields.filter((f) => !topFields.includes(f.name)),
  }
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
