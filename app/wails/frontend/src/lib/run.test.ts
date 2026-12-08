import { describe, expect, it } from 'vitest'
import { appendChunk, elapsed, runFailed, runSummary } from './run'

const done = (o: Partial<Parameters<typeof runSummary>[0]>) => ({
  id: 'run-1', exit: 0, error: '', millis: 420, cut: false, timed_out: false, stopped: false, ...o,
})

describe('appendChunk', () => {
  it('joins a stream to itself and keeps the order of streams', () => {
    let out = appendChunk([], 'stdout', 'a')
    out = appendChunk(out, 'stdout', 'b')
    out = appendChunk(out, 'stderr', 'E')
    out = appendChunk(out, 'stdout', 'c')
    out = appendChunk(out, 'stdout', '')
    expect(out).toEqual([
      { stream: 'stdout', text: 'ab' },
      { stream: 'stderr', text: 'E' },
      { stream: 'stdout', text: 'c' },
    ])
  })
})

describe('elapsed', () => {
  it.each([
    [12, '12 ms'],
    [420, '0.4 s'],
    [9_950, '9.9 s'],
    [12_400, '12 s'],
    [125_000, '2 min 5 s'],
  ])('%s', (ms, want) => {
    expect(elapsed(ms)).toBe(want)
  })
})

describe('runSummary', () => {
  it('gives the exit code, or why it stopped', () => {
    expect(runSummary(done({}))).toBe('exit 0 · 0.4 s')
    expect(runSummary(done({ exit: 3 }))).toBe('exit 3 · 0.4 s')
    expect(runSummary(done({ exit: -1, error: 'stopped after 1m0s', timed_out: true, millis: 60_000 }))).toBe('stopped after 1m0s · 1 min 0 s')
  })
  it('tells failures', () => {
    expect(runFailed(done({}))).toBe(false)
    expect(runFailed(done({ exit: 1 }))).toBe(true)
    expect(runFailed(done({ exit: -1, error: 'stopped' }))).toBe(true)
  })
})
