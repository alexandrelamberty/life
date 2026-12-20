// Attachments in the editor and the item view (section 13, decision 0032):
// helpers that do not touch the editor or the backend.

import { t } from './i18n.svelte'
import { fileKind } from './embeds/filekind'

/** MAX_ATTACHMENT is the size limit of one attached file (model.MaxBlobSize). */
export const MAX_ATTACHMENT = 50 << 20

export interface Insertion {
  from: number // where to insert
  insert: string // the text, references on lines of their own
  cursor: number // where the cursor goes afterwards
}

/**
 * placeRefs inserts references at pos in doc, each on its own line: a
 * newline is added before when pos is not at the start of a line, and after
 * when it is not at the end of one. The cursor ends after the last reference.
 */
/** refMime carries an attachment's reference dragged from the Attachments panel to the editor. */
export const refMime = 'application/x-life-ref'

export function placeRefs(doc: string, pos: number, refs: string[]): Insertion {
  const before = pos > 0 && doc[pos - 1] !== '\n' ? '\n' : ''
  const after = pos < doc.length && doc[pos] !== '\n' ? '\n' : ''
  const body = refs.join('\n')
  return { from: pos, insert: before + body + after, cursor: pos + before.length + body.length }
}

/**
 * changedSpan is the one replacement that turns a into b: what is between
 * their common start and end, so an editor changes no more than that.
 */
export function changedSpan(a: string, b: string): { from: number; to: number; insert: string } {
  const max = Math.min(a.length, b.length)
  let from = 0
  while (from < max && a[from] === b[from]) from++
  let end = 0
  while (end < max - from && a[a.length - 1 - end] === b[b.length - 1 - end]) end++
  return { from, to: a.length - end, insert: b.slice(from, b.length - end) }
}

/** toBase64 encodes bytes for ItemService.AttachData, in chunks so large files fit. */
export function toBase64(bytes: Uint8Array): string {
  let s = ''
  const chunk = 0x8000
  for (let i = 0; i < bytes.length; i += chunk) {
    s += String.fromCharCode(...bytes.subarray(i, i + chunk))
  }
  return btoa(s)
}

/**
 * fileBase64 encodes a file for ItemService.AttachData. The engine's own
 * FileReader does it natively, many times faster than toBase64 on a phone's
 * photo; toBase64 is the fallback where there is none (tests).
 */
export async function fileBase64(b: Blob): Promise<string> {
  if (typeof FileReader === 'undefined') return toBase64(new Uint8Array(await b.arrayBuffer()))
  const url = await new Promise<string>((resolve, reject) => {
    const r = new FileReader()
    r.onload = () => resolve(String(r.result))
    r.onerror = () => reject(r.error ?? new Error(t('err.read_file')))
    r.readAsDataURL(b)
  })
  return url.slice(url.indexOf(',') + 1)
}

/** humanSize formats a byte count as the CLI does, in the app's language (1.5 KB, 1,5 Ko). */
export function humanSize(n: number): string {
  const one = (x: number) => Math.round(x * 10) / 10
  if (n < 1 << 10) return t('size.b', { size: n })
  if (n < 1 << 20) return t('size.kb', { size: one(n / (1 << 10)) })
  if (n < 1 << 30) return t('size.mb', { size: one(n / (1 << 20)) })
  if (n < 2 ** 40) return t('size.gb', { size: one(n / (1 << 30)) })
  return t('size.tb', { size: one(n / 2 ** 40) })
}

/** tooLarge lists the names of files over the limit. */
export function tooLarge(files: { name: string; size: number }[], limit = MAX_ATTACHMENT): string[] {
  return files.filter((f) => f.size > limit).map((f) => f.name)
}

/**
 * canPopOut says whether an attachment in the text gets a "pop out" button
 * (decision 0063): on the desktop only (the phone has one window), not in
 * the window a file popped out into, and only for files the app has a
 * viewer for (not archives and other files only their program shows).
 */
export function canPopOut(o: { mobile: boolean; route: string; mime: string; name: string }): boolean {
  if (o.mobile || inFileWindow(o.route)) return false
  const k = fileKind(o.mime, o.name)
  return k !== 'archive' && k !== 'file'
}

/** inFileWindow is true on the page of a file's own window (decisions 0063, 0076). */
export function inFileWindow(route: string): boolean {
  return route === 'quick-file' || route === 'quick-sharefile'
}

/**
 * canPrint says whether a viewer's file prints from its window (decision
 * 0085): pictures, PDFs, sheets, documents and text. Sound, video, 3D
 * models and files the app has no viewer for do not.
 */
export function canPrint(kind: string): boolean {
  return ['image', 'pdf', 'sheet', 'doc', 'text', 'render'].includes(kind)
}
