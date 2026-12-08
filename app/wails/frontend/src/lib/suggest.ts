/** suggest lists the options that contain text (case ignored), those that start with it first, at most max; an exact match is left out. */
export function suggest(options: string[], text: string, max = 8): string[] {
  const t = text.trim().toLowerCase()
  const hits = options.filter((o) => o.toLowerCase() !== t && o.toLowerCase().includes(t))
  const starts = (o: string) => (o.toLowerCase().startsWith(t) ? 0 : 1)
  return hits.sort((a, b) => starts(a) - starts(b)).slice(0, max)
}
