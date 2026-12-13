import { describe, expect, it } from 'vitest'
import { logText } from './logs'

describe('logText', () => {
  it('writes the lines oldest first, as the file has them', () => {
    const es = [
      { time: '2026-12-13T09:02:00.000+01:00', level: 'ERROR', message: 'sync', attrs: 'why=auto error="no server"' },
      { time: '2026-12-13T09:01:00.000+01:00', level: 'INFO', message: 'opened "life"\nagain', attrs: '' },
    ]
    expect(logText(es)).toBe(
      '2026-12-13T09:01:00.000+01:00 INFO "opened \\"life\\"\\nagain"\n' +
        '2026-12-13T09:02:00.000+01:00 ERROR "sync" why=auto error="no server"',
    )
  })
  it('nothing for no lines', () => expect(logText([])).toBe(''))
})
