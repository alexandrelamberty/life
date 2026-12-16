import { describe, expect, it } from 'vitest'
import { captureName, clock, fitWithin, linuxDesktop, mediaError, recordedType, recordingType } from './capture'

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
    expect(mediaError('photo', err('NotFoundError'), true)).toMatch(/through PipeWire/)
    expect(mediaError('audio', err('NotFoundError'), true)).toBe('No microphone found: attach a file instead.')
  })

  it.each([
    [4000, 3000, 2048, { width: 2048, height: 1536 }],
    [3000, 4000, 2048, { width: 1536, height: 2048 }],
    [1280, 720, 2048, { width: 1280, height: 720 }],
    [2048, 2048, 2048, { width: 2048, height: 2048 }],
    [0, 0, 2048, { width: 1, height: 1 }],
  ])('fitWithin(%d, %d, %d)', (w, h, max, want) => expect(fitWithin(w, h, max)).toEqual(want))

  it('linuxDesktop', () => {
    expect(linuxDesktop('Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/605.1.15')).toBe(true)
    expect(linuxDesktop('Mozilla/5.0 (Linux; Android 14; wv) AppleWebKit/537.36')).toBe(false)
    expect(linuxDesktop('Mozilla/5.0 (Windows NT 10.0; Win64; x64)')).toBe(false)
  })

  it('recordedType names a recording by its bytes', () => {
    const asked = { mime: 'audio/ogg;codecs=opus', ext: 'ogg' }
    const b = (...n: number[]) => new Uint8Array(n)
    expect(recordedType(b(0x4f, 0x67, 0x67, 0x53, 0), asked)).toEqual({ mime: 'audio/ogg', ext: 'ogg' })
    expect(recordedType(b(0x1a, 0x45, 0xdf, 0xa3), asked)).toEqual({ mime: 'audio/webm', ext: 'weba' })
    expect(recordedType(b(0, 0, 0, 0x1c, 0x66, 0x74, 0x79, 0x70, 0x69, 0x73, 0x6f, 0x6d), asked)).toEqual({ mime: 'audio/mp4', ext: 'm4a' })
    expect(recordedType(b(1, 2, 3), asked)).toEqual({ mime: 'audio/ogg', ext: 'ogg' })
    expect(recordedType(b(), { mime: 'audio/webm;codecs=opus', ext: 'weba' })).toEqual({ mime: 'audio/webm', ext: 'weba' })
  })
})
