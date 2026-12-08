import { describe, expect, it } from 'vitest'
import { aboutText, builtOn, versionLine } from './about'
import type { About } from './api'

const about = (p: Partial<About> = {}): About =>
  ({
    version: 'dev', revision: '3f2a9c1', modified: true, built: '2026-12-08T09:00:00Z', go: 'go1.26.0', wails: 'v3.0.0',
    os: 'linux', arch: 'amd64', platform: 'desktop', device_name: 'laptop', device_id: 'D1', server: 'https://x.example',
    database: '/home/me/.local/share/life/life.db', db_bytes: 2048, schema: 5, config_file: '/c', blobs: '/b',
    items: 3, events: 2, tasks: 1, journal: 0, contacts: 4, collections: 3, attachments: 1, attachment_bytes: 1536, pending: 0,
    ...p,
  }) as About

describe('about', () => {
  it('versionLine', () => {
    expect(versionLine(about())).toBe('dev · 3f2a9c1 (modified)')
    expect(versionLine(about({ revision: '', version: 'v0.1.0' }))).toBe('v0.1.0')
  })
  it('builtOn', () => {
    expect(builtOn(about({ built: '' }))).toBe('')
    expect(builtOn(about(), 'en-GB')).toContain('2026')
  })
  it('aboutText leaves paths and names out', () => {
    const t = aboutText(about())
    expect(t).toContain('Life Suite dev · 3f2a9c1 (modified)')
    expect(t).toContain('desktop linux/amd64, go1.26.0, Wails v3.0.0')
    expect(t).toContain('3 items, 2 events, 1 tasks')
    expect(t).toContain('paired, 0 change(s) waiting')
    expect(t).not.toContain('/home/me')
    expect(t).not.toContain('laptop')
    expect(t).not.toContain('x.example')
  })
})
