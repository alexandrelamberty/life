// Running code blocks (decision 0039): the output panel's pure parts.

import type { RunDone } from './api'

export type Stream = 'stdout' | 'stderr'

/** Chunk is a stretch of output from one stream. */
export interface Chunk {
  stream: Stream
  text: string
}

/** appendChunk adds output, joining it to the last chunk when it is the same stream. */
export function appendChunk(out: Chunk[], stream: Stream, text: string): Chunk[] {
  if (!text) return out
  const last = out[out.length - 1]
  if (last && last.stream === stream) return [...out.slice(0, -1), { stream, text: last.text + text }]
  return [...out, { stream, text }]
}

/** elapsed writes a run's length: 12 ms, 0.4 s, 12 s, 2 min 5 s. */
export function elapsed(ms: number): string {
  if (ms < 100) return `${Math.round(ms)} ms`
  if (ms < 10_000) return `${(ms / 1000).toFixed(1)} s`
  const s = Math.round(ms / 1000)
  if (s < 60) return `${s} s`
  return `${Math.floor(s / 60)} min ${s % 60} s`
}

/** runSummary is the panel's status line once a run ended. */
export function runSummary(d: RunDone): string {
  const how = d.error || `exit ${d.exit}`
  return `${how} · ${elapsed(d.millis)}`
}

/** runFailed: the run did not end with exit code 0 by itself. */
export function runFailed(d: RunDone): boolean {
  return !!d.error || d.exit !== 0
}

/** The Run button's tooltip when it cannot run. */
export const runOff = 'Running code is off: set enabled = true under [app.run] in config.toml'
export const saveFirst = 'Save the item to run this block'
