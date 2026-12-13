import { describe, expect, it } from 'vitest'
import { entriesText, kindLabel, shareKind, validShareName } from './shares'

describe('shares', () => {
  it.each([
    ['smb', 'SMB'],
    ['webdav', 'WebDAV'],
    ['sftp', 'SFTP'],
    ['local', 'Folder'],
    ['other', 'other'],
  ])('kindLabel %s', (k, want) => expect(kindLabel(k)).toBe(want))

  it.each([
    ['nas', true],
    ['nas-2', true],
    ['NAS', false],
    ['-nas', false],
    ['', false],
    ['a b', false],
    ['a'.repeat(33), false],
  ])('validShareName %s', (n, want) => expect(validShareName(n)).toBe(want))

  it.each([
    ['/mnt/nas', 'local'],
    ['file:///mnt/nas', 'local'],
    ['C:\\Backups', 'local'],
    ['smb://nas/backup', 'smb'],
    ['SFTP://nas/x', 'sftp'],
    ['https://cloud.example.org/dav', 'webdav'],
    ['davs://nas:5006/x', 'webdav'],
    ['nas', ''],
  ])('shareKind %s', (u, want) => expect(shareKind(u)).toBe(want))

  it('entriesText', () => {
    expect(entriesText(1)).toBe('1 entry')
    expect(entriesText(0)).toBe('0 entries')
  })
})
