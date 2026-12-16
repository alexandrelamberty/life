// Settings → Network shares (decision 0075): words and checks for shares.
import { t } from './i18n.svelte'

const kinds: Record<string, string> = { smb: 'SMB', webdav: 'WebDAV', sftp: 'SFTP', local: '' }

/** kindLabel names a share's protocol. */
export function kindLabel(kind: string): string {
  return kind === 'local' ? t('shares.kind.local') : (kinds[kind] ?? kind)
}

/** validShareName: lower-case letters, digits and dashes, at most 32 (shares.ValidName). */
export function validShareName(name: string): boolean {
  return /^[a-z0-9][a-z0-9-]{0,31}$/.test(name)
}

/** shareKind guesses a URL's protocol while it is typed; "" when unknown. */
export function shareKind(url: string): string {
  const u = url.trim().toLowerCase()
  if (u.startsWith('/') || u.startsWith('file:') || /^[a-z]:\\/.test(u)) return 'local'
  if (u.startsWith('smb://')) return 'smb'
  if (u.startsWith('sftp://')) return 'sftp'
  if (/^(https?|webdavs?|davs?):\/\//.test(u)) return 'webdav'
  return ''
}

/** entriesText is "1 entry", "3 entries". */
export function entriesText(n: number): string {
  return t('shares.entries', { n })
}
