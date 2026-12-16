// The YAML frontmatter of a Life Markdown text, apart from its body, so the
// item editor can show the body alone (decision 0036). The frontmatter is
// kept as text, byte for byte: splitting and joining give back the same
// text, and only setTitle changes it (one line).

export interface Parts {
  /** The frontmatter with both `---` lines and the line end after the second; '' when there is none. */
  meta: string
  body: string
}

/**
 * split cuts a Life Markdown text after the line that closes its
 * frontmatter. A text that does not start with a `---` line, or whose
 * frontmatter is not closed, is all body.
 */
export function split(text: string): Parts {
  const first = /^---\r?\n/.exec(text)
  if (!first) return { meta: '', body: text }
  const close = /^---[ \t]*(\r?\n|$)/m
  const rest = text.slice(first[0].length)
  const m = close.exec(rest)
  if (!m) return { meta: '', body: text }
  const end = first[0].length + m.index + m[0].length
  return { meta: text.slice(0, end), body: text.slice(end) }
}

/** join is the inverse of split. */
export function join(p: Parts): string {
  return p.meta + p.body
}

const titleLine = /^title:[ \t]*(.*?)[ \t]*$/m

/** titleOf reads the frontmatter's top-level title ('' when absent or null). */
export function titleOf(meta: string): string {
  return fieldOf(meta, 'title')
}

/** langOf reads the frontmatter's lang: the item's spelling language (decision 0094); '' when absent. */
export function langOf(meta: string): string {
  return fieldOf(meta, 'lang')
}

/** fieldOf reads a top-level scalar of the frontmatter ('' when absent or null); key is a plain name. */
export function fieldOf(meta: string, key: string): string {
  const m = (key === 'title' ? titleLine : new RegExp(`^${key}:[ \\t]*(.*?)[ \\t]*$`, 'm')).exec(meta)
  if (!m) return ''
  const v = m[1].replace(/\r$/, '')
  if (v.startsWith('"')) {
    try {
      return JSON.parse(v)
    } catch {
      return v
    }
  }
  if (v.startsWith("'") && v.endsWith("'") && v.length >= 2) return v.slice(1, -1).replaceAll("''", "'")
  if (v === '~' || v === 'null' || v === 'Null' || v === 'NULL') return ''
  return v
}

/**
 * setTitle writes the title into the frontmatter, changing only the title
 * line (or adding one after the opening `---` when there is none). The
 * value is written plain when YAML reads it back as the same string, else
 * double-quoted. Without frontmatter the text is returned as is.
 */
export function setTitle(meta: string, title: string): string {
  if (!meta) return meta
  const nl = meta.includes('\r\n') ? '\r\n' : '\n'
  const line = 'title: ' + scalar(title)
  if (titleLine.test(meta)) {
    return meta.replace(titleLine, (whole) => line + (whole.endsWith('\r') ? '\r' : ''))
  }
  const open = /^---\r?\n/.exec(meta)
  const at = open ? open[0].length : 0
  return meta.slice(0, at) + line + nl + meta.slice(at)
}

// YAML 1.1 and 1.2 words and number-like text that a plain scalar would not read back as a string.
const special =
  /^(~|null|true|false|yes|no|on|off|y|n|[-+]?(\.inf|\.nan|\d[\d_]*(\.\d*)?([eE][-+]?\d+)?|0x[\da-fA-F]+|0o[0-7]+|\.\d+([eE][-+]?\d+)?))$/i

/** scalar is a YAML scalar for s: plain when that is safe, else a double-quoted (JSON) string. */
export function scalar(s: string): string {
  const plain =
    s !== '' &&
    !/^[\s\-?:,[\]{}#&*!|>'"%@`]/.test(s) &&
    !/\s$/.test(s) &&
    !/[\n\r\t]/.test(s) &&
    !s.includes(': ') &&
    !s.includes(' #') &&
    !s.endsWith(':') &&
    !special.test(s)
  return plain ? s : JSON.stringify(s)
}
