// Choices the properties panel offers (core/model; the service validates).

const status: Record<string, string[]> = {
  project: ['planned', 'active', 'paused', 'done', 'cancelled'],
  idea: ['seed', 'growing', 'ready', 'done', 'dropped'],
  article: ['unread', 'reading', 'read'],
}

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
