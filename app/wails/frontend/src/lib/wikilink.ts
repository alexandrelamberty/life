// `[[` completion in the editor (section 13: editors offer `[[` completion
// by title, inserting the ID).

export interface Trigger {
  from: number // offset of the first [ of [[
  query: string // text typed after [[
}

/**
 * wikiTrigger finds an open `[[` before the cursor on the current line:
 * not yet closed, without a | (a label is being typed) and not inside
 * backticks. text is the line up to the cursor; lineStart its offset.
 */
export function wikiTrigger(text: string, lineStart = 0): Trigger | null {
  const at = text.lastIndexOf('[[')
  if (at < 0) return null
  const query = text.slice(at + 2)
  if (/[\][|]/.test(query) || query.length > 80) return null
  const ticks = (text.slice(0, at).match(/`/g) ?? []).length
  if (ticks % 2 === 1) return null
  return { from: lineStart + at, query }
}

/** wikiLink is the text inserted for a chosen item. */
export function wikiLink(id: string): string {
  return `[[${id}]]`
}

/** linkMime carries a wikilink dragged from the Links panel to the editor. */
export const linkMime = 'application/x-life-link'

/**
 * placeLink inserts a wikilink at pos in doc, inside the line: a space is
 * added before when the character there is not a space, and after likewise.
 * The cursor ends after the link.
 */
export function placeLink(doc: string, pos: number, link: string): { from: number; insert: string; cursor: number } {
  const before = pos > 0 && !/\s/.test(doc[pos - 1]) ? ' ' : ''
  const after = pos < doc.length && !/\s/.test(doc[pos]) ? ' ' : ''
  return { from: pos, insert: before + link + after, cursor: pos + before.length + link.length }
}

/**
 * closedAfter is how many characters of after (the line after the cursor)
 * to replace along with a completion: the editor closes brackets as they
 * are typed, so `[[` is followed by `]]` and `{{<` by `}}`. Replacing only
 * up to the cursor would leave them after the inserted link or shortcode.
 */
export function closedAfter(after: string, close: string): number {
  return after.startsWith(close) ? close.length : 0
}
