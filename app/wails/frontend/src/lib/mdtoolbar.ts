// The phone editor's toolbar (section 12: a plain Markdown editor with a
// toolbar): what each button does to the text and the selection. Pure, so
// it is tested without a text area.

export type Action = 'bold' | 'italic' | 'code' | 'heading' | 'list' | 'task' | 'link' | 'wikilink'

export interface Edit {
  text: string
  start: number // selection start
  end: number // selection end
}

/** apply runs a toolbar action on text with the selection start..end. */
export function apply(action: Action, text: string, start: number, end: number): Edit {
  if (start > end) [start, end] = [end, start]
  switch (action) {
    case 'bold':
      return wrap(text, start, end, '**')
    case 'italic':
      return wrap(text, start, end, '_')
    case 'code':
      return wrap(text, start, end, '`')
    case 'heading':
      return prefixLines(text, start, end, (l) => (/^#{1,5} /.test(l) ? '#' + l : /^###### /.test(l) ? l.slice(7) : '## ' + l))
    case 'list':
      return prefixLines(text, start, end, (l) => (/^- (?!\[[ xX]\] )/.test(l) ? l.slice(2) : '- ' + l.replace(/^- \[[ xX]\] /, '')))
    case 'task':
      return prefixLines(text, start, end, (l) =>
        /^- \[[ xX]\] /.test(l) ? l.slice(6) : /^- /.test(l) ? '- [ ] ' + l.slice(2) : '- [ ] ' + l,
      )
    case 'link': {
      const sel = text.slice(start, end)
      const ins = `[${sel}](url)`
      const out = text.slice(0, start) + ins + text.slice(end)
      // Empty selection: the cursor goes between the brackets; else "url" is selected.
      if (!sel) return { text: out, start: start + 1, end: start + 1 }
      const u = start + sel.length + 3
      return { text: out, start: u, end: u + 3 }
    }
    case 'wikilink': {
      // [[ starts the completion; a selection becomes the link's text to search.
      const sel = text.slice(start, end)
      const out = text.slice(0, start) + '[[' + sel + text.slice(end)
      const c = start + 2 + sel.length
      return { text: out, start: c, end: c }
    }
  }
}

/** wrap puts mark around the selection, or takes it away when already there. */
function wrap(text: string, start: number, end: number, mark: string): Edit {
  const n = mark.length
  if (start >= n && text.slice(start - n, start) === mark && text.slice(end, end + n) === mark) {
    return { text: text.slice(0, start - n) + text.slice(start, end) + text.slice(end + n), start: start - n, end: end - n }
  }
  const sel = text.slice(start, end)
  if (sel.length > 2 * n && sel.startsWith(mark) && sel.endsWith(mark)) {
    return { text: text.slice(0, start) + sel.slice(n, -n) + text.slice(end), start, end: end - 2 * n }
  }
  return { text: text.slice(0, start) + mark + sel + mark + text.slice(end), start: start + n, end: end + n }
}

/** prefixLines changes every line the selection touches with f. */
function prefixLines(text: string, start: number, end: number, f: (line: string) => string): Edit {
  const from = text.lastIndexOf('\n', start - 1) + 1
  let to = text.indexOf('\n', end > start && text[end - 1] === '\n' ? end - 1 : end)
  if (to < 0) to = text.length
  const lines = text.slice(from, to).split('\n')
  const changed = lines.map(f).join('\n')
  const out = text.slice(0, from) + changed + text.slice(to)
  if (start === end) {
    // Keep the cursor where it was in its line, moved by what changed before it.
    const pos = Math.max(from, start + (changed.length - (to - from)))
    return { text: out, start: pos, end: pos }
  }
  return { text: out, start: from, end: from + changed.length }
}
