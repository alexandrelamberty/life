// Settings → Server (decision 0073): words for the server's backups and
// its last restore.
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
  let s = `${b.blobs} ${b.blobs === 1 ? 'file' : 'files'} (${humanSize(b.blob_bytes)})`
  if (b.missing_blobs) s += `, ${b.missing_blobs} missing`
  return s
}

/** restoreText says how the last restore went, in one sentence. */
export function restoreText(r: RestoreStatus): string {
  switch (r.state) {
    case 'running':
      return `Restoring ${r.name}…`
    case 'failed':
      return `Restoring ${r.name} failed: ${r.error}. Nothing was changed.`
  }
  let s = `Restored ${r.name}`
  if (r.files) s += `; ${r.files} attachment ${r.files === 1 ? 'file' : 'files'} copied back`
  if (r.error) s += `; ${r.error}`
  return s + '.'
}
