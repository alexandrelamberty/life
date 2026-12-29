import { describe, expect, it } from 'vitest'
import { attention, merged, summary } from './importreport'
import type { ImportNote, ImportReport } from './api'

const note = (path: string, status: string, problems: string[] | null = null): ImportNote => ({
  path,
  title: path,
  category: '',
  tags: null,
  created: '',
  updated: '',
  status,
  lenient: false,
  attachments: null,
  links: 0,
  problems,
})

const report = (over: Partial<ImportReport>): ImportReport => ({
  dir: '/n',
  notebook: 'notes',
  type: 'note' as ImportReport['type'],
  dry_run: true,
  notes: null,
  added: 0,
  existing: 0,
  failed: 0,
  lenient: 0,
  attachments: 0,
  attachment_bytes: 0,
  links: 0,
  categories: null,
  merged: null,
  skipped: null,
  ...over,
})

describe('importreport', () => {
  it('summary', () => {
    expect(summary(report({ added: 1 }))).toBe('1 note to add')
    expect(summary(report({ dry_run: false, added: 226, existing: 2, failed: 1 }))).toBe(
      '226 notes added, 2 notes already imported, 1 note failed',
    )
    expect(summary(report({ type: 'project' as ImportReport['type'], added: 2, existing: 1 }))).toBe(
      '2 projects to add, 1 project already imported',
    )
  })

  it('attention lists failed notes first, then those with problems', () => {
    const rep = report({
      notes: [note('b.md', 'add', ['tag dropped']), note('a.md', 'add'), note('c.md', 'failed', ['too long'])],
    })
    expect(attention(rep).map((n) => n.path)).toEqual(['c.md', 'b.md'])
  })

  it('merged', () => {
    expect(merged(report({ merged: { tools: 'Tools', Softwares: 'Software' } }))).toEqual([
      ['Softwares', 'Software'],
      ['tools', 'Tools'],
    ])
    expect(merged(report({}))).toEqual([])
  })
})
