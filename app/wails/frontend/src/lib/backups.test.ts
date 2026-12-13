import { describe, expect, it } from 'vitest'
import type { BackupInfo, RestoreStatus } from '../../bindings/life/core/syncapi/models'
import { filesText, restoreText, validTime } from './backups'

describe('validTime', () => {
  it.each([
    ['', true],
    ['03:30', true],
    ['00:00', true],
    ['23:59', true],
    ['24:00', false],
    ['12:60', false],
    ['3:30', false],
    ['0330', false],
    ['03:30 ', false],
  ])('%j → %s', (at, want) => expect(validTime(at)).toBe(want))
})

const info = (blobs: number, bytes: number, missing = 0) =>
  ({ blobs, blob_bytes: bytes, missing_blobs: missing }) as BackupInfo

describe('filesText', () => {
  it.each([
    [info(0, 0), '0 files (0 B)'],
    [info(1, 2048), '1 file (2.0 KB)'],
    [info(3, 3 << 20, 1), '3 files (3.0 MB), 1 missing'],
  ])('%j', (b, want) => expect(filesText(b)).toBe(want))
})

const st = (s: Partial<RestoreStatus>) => ({ name: 'N', started: '', ...s }) as RestoreStatus

describe('restoreText', () => {
  it.each([
    [st({ state: 'running' }), 'Restoring N…'],
    [st({ state: 'failed', error: 'bad' }), 'Restoring N failed: bad. Nothing was changed.'],
    [st({ state: 'done' }), 'Restored N.'],
    [st({ state: 'done', files: 1 }), 'Restored N; 1 attachment file copied back.'],
    [st({ state: 'done', files: 2, error: 'attachment files: x' }), 'Restored N; 2 attachment files copied back; attachment files: x.'],
  ])('%j', (r, want) => expect(restoreText(r)).toBe(want))
})
