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
