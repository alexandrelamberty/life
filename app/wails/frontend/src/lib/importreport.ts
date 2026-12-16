// What Settings → Import shows of an import report (decisions 0041, 0084).
import { t, tx } from './i18n.svelte'
import type { ImportNote, ImportReport } from './api'

/** attention lists the notes that failed or were read with problems, failed first. */
export function attention(rep: ImportReport): ImportNote[] {
  const notes = (rep.notes ?? []).filter((n) => n.status === 'failed' || (n.problems?.length ?? 0) > 0)
  return notes.sort((a, b) => Number(b.status === 'failed') - Number(a.status === 'failed') || a.path.localeCompare(b.path))
}

/** summary is one line on what the import did, or would do in a dry run. */
export function summary(rep: ImportReport): string {
  const n = (x: number) => countText(rep.type || 'note', x)
  const parts = [t(rep.dry_run ? 'import.sum.to_add' : 'import.sum.added', { what: n(rep.added) })]
  if (rep.existing) parts.push(t('import.sum.existing', { what: n(rep.existing) }))
  if (rep.failed) parts.push(t(rep.dry_run ? 'import.sum.would_fail' : 'import.sum.failed', { what: n(rep.failed) }))
  return parts.join(', ')
}

/** countText is "3 notes" for a type of item. */
export function countText(type: string, n: number): string {
  return tx(`count.${type}`, { n })
}

/** merged lists the category spellings made one, as [old, new], by old. */
export function merged(rep: ImportReport): [string, string][] {
  return Object.entries(rep.merged ?? {})
    .filter((e): e is [string, string] => !!e[1])
    .sort((a, b) => a[0].localeCompare(b[0]))
}
