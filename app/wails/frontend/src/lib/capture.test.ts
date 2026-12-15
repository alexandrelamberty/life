import { describe, expect, it } from 'vitest'
import { captureName, clock, mediaError, recordingType } from './capture'

describe('capture (decision 0087)', () => {
  it('recordingType takes the first the engine records', () => {
    expect(recordingType(() => true)).toEqual({ mime: 'audio/ogg;codecs=opus', ext: 'ogg' })
    expect(recordingType((m) => m.startsWith('audio/webm'))).toEqual({ mime: 'audio/webm;codecs=opus', ext: 'weba' })
    expect(recordingType((m) => m === 'audio/mp4')).toEqual({ mime: 'audio/mp4', ext: 'm4a' })
    expect(recordingType(() => false)).toBeNull()
  })

  it('captureName', () => {
    const d = new Date(2026, 11, 5, 9, 4, 7)
    expect(captureName('photo', 'jpg', d)).toBe('photo-2026-12-05-090407.jpg')
    expect(captureName('audio', 'weba', d)).toBe('recording-2026-12-05-090407.weba')
  })

  it.each([
    [0, '0:00'],
    [7400, '0:07'],
    [65000, '1:05'],
    [3723000, '1:02:03'],
    [-5, '0:00'],
  ])('clock(%d)', (ms, want) => expect(clock(ms)).toBe(want))

  it('mediaError', () => {
    const err = (name: string) => Object.assign(new Error('x'), { name })
    expect(mediaError('photo', err('NotAllowedError'))).toMatch(/may not use the camera/)
    expect(mediaError('audio', err('NotFoundError'))).toBe('No microphone found: attach a file instead.')
    expect(mediaError('photo', err('NotReadableError'))).toMatch(/camera is in use/)
    expect(mediaError('audio', new Error('boom'))).toBe('Cannot use the microphone: boom')
  })
})
