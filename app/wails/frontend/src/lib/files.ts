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
