// Settings → About: the version line and the text "Copy details" puts on
// the clipboard, for a bug report.

import type { About } from './api'
import { humanSize } from './attach'

/** versionLine: "dev · 3f2a9c1 (modified)". */
export function versionLine(a: About): string {
  let s = a.version || 'dev'
  if (a.revision) s += ` · ${a.revision}${a.modified ? ' (modified)' : ''}`
  return s
}

/** builtOn writes the commit's time as a date, or '' when unknown. */
export function builtOn(a: About, locale?: string): string {
  if (!a.built) return ''
  const d = new Date(a.built)
  return isNaN(d.getTime()) ? a.built : d.toLocaleString(locale, { dateStyle: 'medium', timeStyle: 'short' })
}

/** aboutText is the plain-text report. Paths and names stay out: it may be pasted in public. */
export function aboutText(a: About): string {
  return [
    `Life Suite ${versionLine(a)}`,
    a.built ? `built from a commit of ${a.built}` : '',
    `${a.platform} ${a.os}/${a.arch}, ${a.go}${a.wails ? `, Wails ${a.wails}` : ''}`,
    `database schema ${a.schema}, ${humanSize(a.db_bytes)}; ${a.items} items, ${a.events} events, ${a.tasks} tasks, ` +
      `${a.journal} journal entries, ${a.contacts} contacts, ${a.attachments} attachments (${humanSize(a.attachment_bytes)})`,
    `${a.server ? 'paired' : 'not paired'}, ${a.pending} change(s) waiting`,
  ]
    .filter(Boolean)
    .join('\n')
}
