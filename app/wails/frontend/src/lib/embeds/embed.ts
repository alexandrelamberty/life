// Attachment shortcodes (decision 0037). core/render turns
// `{{< audio <id> start=1:30 >}}` into a placeholder,
// <div class="life-embed" data-kind="audio" data-id=… data-mime=… data-args=…>
// around a link to the file; Markdown.svelte mounts the viewer registered
// for the kind (viewers.ts) into it. These helpers are pure.

/** Embed is what a viewer gets: the attachment and the shortcode's arguments. */
export interface Embed {
  kind: string
  id: string
  mime: string
  /** key=value arguments; a bare flag has the value '' */
  args: Record<string, string>
  /** the file name (the fallback link's text) */
  name: string
  /** the file's size in bytes; 0 when unknown */
  size: number
  /** where the app serves the file */
  src: string
  /**
   * A file that is not an attachment (a file of a share in Files, decision
   * 0076) brings its own actions: open in its program and pop out, in place
   * of the attachment's (by id).
   */
  open?: () => void
  popOut?: () => void
  /** asks where to save a copy and saves it; false when the user cancels (decision 0085) */
  save?: () => Promise<boolean>
  /** a file of a share: the viewers that need Go read it there (lib/embeds/source.ts) */
  share?: { share: string; path: string }
}

const idPattern = /^[0-9A-Z]{26}$/

/** readEmbed reads a placeholder; null when it is not one. */
export function readEmbed(el: { dataset: Record<string, string | undefined>; textContent: string | null }): Embed | null {
  const kind = el.dataset.kind ?? ''
  const id = el.dataset.id ?? ''
  if (!/^[a-z][a-z0-9-]*$/.test(kind) || !idPattern.test(id)) return null
  return {
    kind,
    id,
    mime: el.dataset.mime ?? '',
    args: Object.fromEntries(new URLSearchParams(el.dataset.args ?? '')),
    name: (el.textContent ?? '').trim() || id,
    size: /^\d{1,15}$/.test(el.dataset.size ?? '') ? Number(el.dataset.size) : 0,
    src: attachmentSrc(id),
  }
}

/** attachmentSrc is where the app serves an attachment. */
export function attachmentSrc(id: string): string {
  return '/attachment/' + id
}

/** embedKey tells placeholders apart, so a viewer survives a new rendering of the same text. */
export function embedKey(e: Embed, nth: number): string {
  return [e.kind, e.id, new URLSearchParams(e.args).toString(), nth].join('|')
}

/** flag is true for a bare flag or a true-ish value (loop, loop=true, loop=1). */
export function flag(args: Record<string, string>, key: string): boolean {
  if (!(key in args)) return false
  return ['', 'true', '1', 'yes', 'on'].includes(args[key].toLowerCase())
}

/**
 * cssLength is a safe CSS length from an argument: a number with px, rem,
 * em, %, vh or vw (a bare number is px). Anything else is undefined, so an
 * argument never writes other CSS.
 */
export function cssLength(v: string | undefined): string | undefined {
  const m = /^(\d{1,5}(?:\.\d{1,3})?)(px|rem|em|%|vh|vw)?$/.exec((v ?? '').trim())
  if (!m) return undefined
  return m[1] + (m[2] ?? 'px')
}

/** seconds reads a time: 90, 1:30, 1:02:03 or 1m30s; undefined when it is none. */
export function seconds(v: string | undefined): number | undefined {
  const s = (v ?? '').trim()
  if (/^\d+(\.\d+)?$/.test(s)) return Number(s)
  if (/^\d+(:\d{1,2}){1,2}$/.test(s)) return s.split(':').reduce((t, p) => t * 60 + Number(p), 0)
  const m = /^(?:(\d+)h)?(?:(\d+)m)?(?:(\d+(?:\.\d+)?)s)?$/.exec(s)
  if (m && s !== '') return Number(m[1] ?? 0) * 3600 + Number(m[2] ?? 0) * 60 + Number(m[3] ?? 0)
  return undefined
}

/** positive reads a whole number above zero; undefined when it is none. */
export function positive(v: string | undefined): number | undefined {
  const s = (v ?? '').trim()
  if (!/^\d{1,7}$/.test(s)) return undefined
  const n = Number(s)
  return n > 0 ? n : undefined
}

/** fence wraps text in a Markdown code fence longer than any backtick run inside it. */
export function fence(text: string, lang = ''): string {
  const longest = Math.max(0, ...(text.match(/`+/g) ?? []).map((r) => r.length))
  const f = '`'.repeat(Math.max(3, longest + 1))
  return `${f}${lang.replace(/[^A-Za-z0-9_+.#-]/g, '')}\n${text}${text.endsWith('\n') ? '' : '\n'}${f}\n`
}

const langByExt: Record<string, string> = {
  go: 'go', py: 'python', js: 'javascript', mjs: 'javascript', ts: 'typescript', rs: 'rust', c: 'c', h: 'c',
  cpp: 'cpp', java: 'java', kt: 'kotlin', rb: 'ruby', php: 'php', sh: 'bash', bash: 'bash', zsh: 'bash',
  sql: 'sql', json: 'json', yaml: 'yaml', yml: 'yaml', toml: 'toml', xml: 'xml', css: 'css', svelte: 'html',
  lua: 'lua', swift: 'swift', ini: 'ini', diff: 'diff', patch: 'diff', dockerfile: 'docker',
}

/** languageOf is the highlighting language of a file name, or ''. */
export function languageOf(name: string): string {
  const base = name.toLowerCase()
  if (base === 'dockerfile') return 'docker'
  const ext = base.includes('.') ? base.slice(base.lastIndexOf('.') + 1) : ''
  return langByExt[ext] ?? ''
}

/**
 * shortcodeTrigger finds a shortcode being typed at the start of a line
 * (before is the line up to the cursor, lineFrom its offset in the text):
 * where `{{<` starts, and what follows it.
 */
export function shortcodeTrigger(before: string, lineFrom: number): { from: number; query: string } | null {
  const m = /^( {0,3})\{\{<\s*([\w.-]*)$/.exec(before)
  return m ? { from: lineFrom + m[1].length, query: m[2] } : null
}

/** shortcode is the text that embeds attachment id with the viewer its type picks. */
export function shortcode(id: string): string {
  return `{{< attachment ${id} >}}`
}
