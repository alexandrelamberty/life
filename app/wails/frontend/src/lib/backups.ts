// Settings → Server (decision 0073): words for the server's backups and
// its last restore.
import { t } from './i18n.svelte'
import type { BackupInfo, RestoreStatus } from '../../bindings/life/core/syncapi/models'
import { humanSize } from './attach'

/** validTime: a daily time HH:MM, or "" (no daily backup). */
export function validTime(at: string): boolean {
  if (at === '') return true
  const m = /^(\d{2}):(\d{2})$/.exec(at)
  return !!m && Number(m[1]) < 24 && Number(m[2]) < 60
}

/** filesText: "3 files (2.1 MB)", with the files the server lacked. */
export function filesText(b: BackupInfo): string {
  let s = t('backups.files', { n: b.blobs, size: humanSize(b.blob_bytes) })
  if (b.missing_blobs) s += t('backups.missing', { n: b.missing_blobs })
  return s
}

/** restoreText says how the last restore went, in one sentence. */
export function restoreText(r: RestoreStatus): string {
  switch (r.state) {
    case 'running':
      return t('backups.restoring', { name: r.name })
    case 'failed':
      return t('backups.failed', { name: r.name, error: r.error ?? '' })
  }
  let s = t('backups.restored', { name: r.name })
  if (r.files) s += t('backups.copied_back', { n: r.files })
  if (r.error) s += `; ${r.error}`
  return s + '.'
}
