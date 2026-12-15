// What Settings → Import shows of an import report (decisions 0041, 0084).
import type { ImportNote, ImportReport } from './api'

/** attention lists the notes that failed or were read with problems, failed first. */
export function attention(rep: ImportReport): ImportNote[] {
  const notes = (rep.notes ?? []).filter((n) => n.status === 'failed' || (n.problems?.length ?? 0) > 0)
  return notes.sort((a, b) => Number(b.status === 'failed') - Number(a.status === 'failed') || a.path.localeCompare(b.path))
}

/** summary is one line on what the import did, or would do in a dry run. */
export function summary(rep: ImportReport): string {
  const t = rep.type || 'note'
  const n = (x: number) => `${x.toLocaleString()} ${x === 1 ? t : t + 's'}`
  const parts = [`${n(rep.added)} ${rep.dry_run ? 'to add' : 'added'}`]
  if (rep.existing) parts.push(`${n(rep.existing)} already imported`)
  if (rep.failed) parts.push(`${n(rep.failed)} ${rep.dry_run ? 'would fail' : 'failed'}`)
  return parts.join(', ')
}

/** merged lists the category spellings made one, as [old, new], by old. */
export function merged(rep: ImportReport): [string, string][] {
  return Object.entries(rep.merged ?? {})
    .filter((e): e is [string, string] => !!e[1])
    .sort((a, b) => a[0].localeCompare(b[0]))
}
