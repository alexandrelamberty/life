// Files (decision 0076): a file manager over the network shares. Where a
// folder is in the route, its breadcrumbs, and the viewer of a file.

import { t } from './i18n.svelte'
import type { Embed } from './embeds/embed'
import { href, itemTypes } from './route'

/** FilesPlace is the share, folder and selected file a Files route names. */
export interface FilesPlace {
  share: string
  path: string
  file: string
}

/** filesPlace reads #/files/<share>/<folder…>?file=<name>. */
export function filesPlace(params: string[], query: Record<string, string>): FilesPlace {
  return { share: params[0] ?? '', path: params.slice(1).filter(Boolean).join('/'), file: query.file ?? '' }
}

/** filesHref is the route of a folder of a share, with a file selected. */
export function filesHref(share: string, path = '', file = ''): string {
  const h = href('files', share, ...path.split('/'))
  return file ? `${h}?file=${encodeURIComponent(file)}` : h
}

/** quickShareFile reads the pop-out window's route: #/quick-sharefile/<share>/<path…>. */
export function quickShareFile(params: string[]): { share: string; path: string } {
  return { share: params[0] ?? '', path: params.slice(1).join('/') }
}

/** treeKey names a folder of a share in the folder tree. */
export function treeKey(share: string, path: string): string {
  return share + '\0' + path
}

/** joinPath is a path in a folder. */
export function joinPath(dir: string, name: string): string {
  return dir ? `${dir}/${name}` : name
}

/** parentPath is the folder a path is in; "" for the root. */
export function parentPath(p: string): string {
  const i = p.lastIndexOf('/')
  return i < 0 ? '' : p.slice(0, i)
}

/** baseName is the last part of a path. */
export function baseName(p: string): string {
  return p.slice(p.lastIndexOf('/') + 1)
}

export interface Crumb {
  label: string
  path: string
}

/** crumbs are the share and each folder down to path. */
export function crumbs(share: string, path: string): Crumb[] {
  const out: Crumb[] = [{ label: share, path: '' }]
  let at = ''
  for (const seg of path.split('/').filter(Boolean)) {
    at = joinPath(at, seg)
    out.push({ label: seg, path: at })
  }
  return out
}

/**
 * canMoveInto says whether files and folders of a share may be dropped on
 * (moved into) the folder toDir of the same share (decision 0086): not a
 * folder into itself or below itself, and not when every one is in toDir
 * already.
 */
export function canMoveInto(paths: string[], toDir: string): boolean {
  if (!paths.length) return false
  if (paths.some((p) => p === '' || p === toDir || toDir.startsWith(p + '/'))) return false
  return paths.some((p) => parentPath(p) !== toDir)
}

/**
 * movedTo is where the folder path is after paths moved into dir: below the
 * one of them that held it, when that one is in entries (what moved), else
 * where it was.
 */
export function movedTo(path: string, paths: string[], dir: string, entries: { path: string }[]): string {
  const p = paths.find((x) => path === x || path.startsWith(x + '/'))
  if (!p) return path
  const to = joinPath(dir, baseName(p))
  return entries.some((e) => e.path === to) ? to + path.slice(p.length) : path
}

/** MoveOutcome is what FileService.Move answers, as the notice reads it. */
export interface MoveOutcome {
  moved: number
  there: number
  exists: string[] | null
  failed: { path: string; error: string }[] | null
}

/** moveNotice is the notice after a move into the folder named to; error when nothing moved and something failed. */
export function moveNotice(r: MoveOutcome, to: string): { text: string; error: boolean } {
  const parts: string[] = []
  if (r.moved) parts.push(t('files.moved', { n: r.moved, to }))
  else if (r.there && !r.exists?.length && !r.failed?.length) parts.push(t('move.already_one', { to }))
  if (r.moved && r.there) parts.push(t('files.there', { n: r.there }))
  const exists = r.exists ?? []
  if (exists.length) parts.push(t('files.exists', { to, names: exists.join(', ') }))
  const failed = r.failed ?? []
  if (failed.length)
    parts.push(
      failed.length === 1
        ? t('files.failed_one', { name: baseName(failed[0].path), error: failed[0].error })
        : t('files.failed', { n: failed.length, error: failed[0].error }),
    )
  return { text: parts.join('; '), error: !r.moved && (exists.length > 0 || failed.length > 0) }
}

/** validFileName: a name for a new file or folder (FileService refuses / and \). */
export function validFileName(name: string): boolean {
  const n = name.trim()
  return n !== '' && n !== '.' && n !== '..' && !/[/\\\0]/.test(n)
}

/**
 * fileEmbed is a viewer's embed for a file of a share: the viewers read it
 * from its URL, or through FileService by its share and path.
 */
export function fileEmbed(
  share: string,
  f: { name: string; path: string; mime: string; size: number; viewer: string; url: string },
  args: Record<string, string> = {},
): Embed {
  return { kind: f.viewer, id: '', mime: f.mime, args, name: f.name, size: f.size, src: f.url, share: { share, path: f.path } }
}

/** countText is "2 folders, 1 file"; "Empty" for none. */
export function countText(entries: { dir: boolean }[]): string {
  const dirs = entries.filter((e) => e.dir).length
  const files = entries.length - dirs
  const parts = []
  if (dirs) parts.push(t('files.folders', { n: dirs }))
  if (files) parts.push(t('files.files', { n: files }))
  return parts.join(', ') || t('files.empty')
}

/** attachable says whether a search result is an item a file can be attached to. */
export function attachable(kind: string): boolean {
  return (itemTypes as readonly string[]).includes(kind)
}

// The v0.9 redesign of Files (decisions 0104, 0105): system folders,
// type badges, sorting, storage use.

/**
 * isSystemName says whether a file or folder is one people do not open: a
 * NAS's bins, snapshots and thumbnails (#recycle, @eaDir), Windows' and
 * macOS's own (System Volume Information, $RECYCLE.BIN, ._file), and
 * hidden dot files. Files hides them until "Show".
 */
export function isSystemName(name: string): boolean {
  if (/^[.#@$~]/.test(name)) return true
  return ['system volume information', 'lost+found', 'thumbs.db', 'desktop.ini'].includes(name.toLowerCase())
}

/** ext is a file name's extension, lower-case, without its dot; "" for none. */
export function ext(name: string): string {
  const i = name.lastIndexOf('.')
  return i > 0 ? name.slice(i + 1).toLowerCase() : ''
}

/** FileFamily is a file's kind, for its badge's colour and its "Kind" column. */
export type FileFamily = 'folder' | 'pdf' | 'image' | 'word' | 'writer' | 'sheet' | 'slides' | 'audio' | 'video' | 'text' | 'code' | 'archive' | 'file'

const families: Record<string, FileFamily> = {
  pdf: 'pdf',
  doc: 'word',
  docx: 'word',
  rtf: 'word',
  odt: 'writer',
  xls: 'sheet',
  xlsx: 'sheet',
  ods: 'sheet',
  csv: 'sheet',
  ppt: 'slides',
  pptx: 'slides',
  odp: 'slides',
  md: 'text',
  markdown: 'text',
  txt: 'text',
  json: 'code',
  xml: 'code',
  yaml: 'code',
  yml: 'code',
  toml: 'code',
  html: 'code',
  htm: 'code',
  zip: 'archive',
  gz: 'archive',
  tgz: 'archive',
  '7z': 'archive',
  rar: 'archive',
  tar: 'archive',
  xz: 'archive',
}

/** family is a file's kind, from its extension, else its media type. */
export function family(f: { name: string; mime?: string; dir?: boolean }): FileFamily {
  if (f.dir) return 'folder'
  const k = families[ext(f.name)]
  if (k) return k
  const m = f.mime ?? ''
  if (m.startsWith('image/')) return 'image'
  if (m.startsWith('audio/')) return 'audio'
  if (m.startsWith('video/')) return 'video'
  if (m.startsWith('text/')) return 'text'
  return 'file'
}

/** familyColor is the palette colour (decision 0098) of a file's badge. */
export function familyColor(k: FileFamily): string {
  switch (k) {
    case 'pdf':
      return 'var(--c-red)'
    case 'image':
      return 'var(--c-purple)'
    case 'word':
    case 'writer':
      return 'var(--c-blue)'
    case 'sheet':
      return 'var(--c-green)'
    case 'slides':
      return 'var(--c-orange)'
    case 'audio':
    case 'video':
      return 'var(--c-pink)'
    case 'text':
    case 'code':
      return 'var(--c-teal)'
    case 'archive':
      return 'var(--c-yellow)'
  }
  return 'var(--fg-muted)'
}

const badgeNames: Record<string, string> = { docx: 'DOC', xlsx: 'XLS', pptx: 'PPT', jpeg: 'JPG', markdown: 'MD', tiff: 'TIF', htm: 'HTML' }

/** badgeText is the badge's few letters: PDF, JPG, DOC; "" for no extension. */
export function badgeText(name: string): string {
  const e = ext(name)
  return (badgeNames[e] ?? e).slice(0, 4).toUpperCase()
}

// i18n: files.kind.*
/** kindText is the "Kind" column: Folder, PDF, JPEG image, Word… */
export function kindText(f: { name: string; mime?: string; dir?: boolean }): string {
  const k = family(f)
  if (k === 'image' || k === 'audio' || k === 'video') {
    const e = badgeText(f.name)
    return e ? t(`files.kind.${k}_of`, { ext: e === 'JPG' ? 'JPEG' : e }) : t(`files.kind.${k}`)
  }
  if (k === 'file') {
    const e = badgeText(f.name)
    return e ? t('files.kind.file_of', { ext: e }) : t('files.kind.file')
  }
  return t(`files.kind.${k}`)
}

/** SortKey is a column the list sorts by. */
export type SortKey = 'name' | 'kind' | 'size' | 'modified'

export interface Sort {
  key: SortKey
  desc: boolean
}

const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })

/**
 * sortEntries sorts a folder's entries by a column: folders first always,
 * then the column (ties by name, ascending). Modified compares the times,
 * "" (unknown) last.
 */
export function sortEntries<T extends { name: string; dir: boolean; size: number; modified: string; mime?: string }>(list: T[], s: Sort): T[] {
  const sign = s.desc ? -1 : 1
  const time = (e: T) => (e.modified ? Date.parse(e.modified) : NaN)
  const by = (a: T, b: T): number => {
    switch (s.key) {
      case 'kind':
        return collator.compare(kindText(a), kindText(b))
      case 'size':
        return a.size - b.size
      case 'modified':
        return time(a) - time(b)
    }
    return collator.compare(a.name, b.name)
  }
  return [...list].sort((a, b) => {
    if (a.dir !== b.dir) return a.dir ? -1 : 1
    if (s.key === 'modified' && isNaN(time(a)) !== isNaN(time(b))) return isNaN(time(a)) ? 1 : -1
    return sign * by(a, b) || collator.compare(a.name, b.name)
  })
}

/** nextSort is the sort after a click on a column's header: the same column turns round, another starts ascending (newest first for modified, largest first for size). */
export function nextSort(cur: Sort, key: SortKey): Sort {
  if (cur.key === key) return { key, desc: !cur.desc }
  return { key, desc: key === 'modified' || key === 'size' }
}

/** readSort reads a kept sort ("size-desc"); name ascending when unreadable. */
export function readSort(v: string | null): Sort {
  const m = /^(name|kind|size|modified)-(asc|desc)$/.exec(v ?? '')
  return m ? { key: m[1] as SortKey, desc: m[2] === 'desc' } : { key: 'name', desc: false }
}

/** sortText writes a sort to keep it. */
export function sortText(s: Sort): string {
  return `${s.key}-${s.desc ? 'desc' : 'asc'}`
}

/** matches says whether an entry is found by the folder's search: its name or a tag holds every word. */
export function matches(e: { name: string; tags?: string[] | null }, text: string): boolean {
  const words = text.toLowerCase().split(/\s+/).filter(Boolean)
  const hay = [e.name, ...(e.tags ?? []).map((x) => '#' + x)].join(' ').toLowerCase()
  return words.every((w) => hay.includes(w))
}

/** StorageLevel is how full a share is: amber from 70 %, red from 90 %. */
export type StorageLevel = 'ok' | 'warn' | 'full'

export function storageLevel(used: number, total: number): StorageLevel {
  if (total <= 0) return 'ok'
  const r = used / total
  return r >= 0.9 ? 'full' : r >= 0.7 ? 'warn' : 'ok'
}

/** totalSize is the size of the files of a list (folders count nothing). */
export function totalSize(list: { dir: boolean; size: number }[]): number {
  return list.reduce((n, e) => n + (e.dir ? 0 : e.size), 0)
}

/** pinned says whether a folder is pinned. */
export function isPinned(pins: { share: string; path: string }[], share: string, path: string): boolean {
  return pins.some((p) => p.share === share && p.path === path)
}

/** togglePin pins a folder at the end, or unpins it. */
export function togglePin(pins: { share: string; path: string }[], share: string, path: string): { share: string; path: string }[] {
  return isPinned(pins, share, path) ? pins.filter((p) => !(p.share === share && p.path === path)) : [...pins, { share, path }]
}
