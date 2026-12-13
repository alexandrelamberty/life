// Settings → Logs (decision 0067).
import type { LogEntry } from './api'

/** shown is how many of the newest lines the page reads. */
export const shown = 500

/** logText is the lines as the file has them, oldest first, for Copy. */
export function logText(entries: LogEntry[]): string {
  return entries
    .slice()
    .reverse()
    .map((e) => `${e.time} ${e.level} ${JSON.stringify(e.message)}${e.attrs ? ' ' + e.attrs : ''}`)
    .join('\n')
}
