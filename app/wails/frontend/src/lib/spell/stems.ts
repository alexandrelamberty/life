// Word completion from a dictionary (decision 0095): Hunspell cannot list
// words, so completions come from the .dic file's stems, the words before
// their flags (49 000 in English), matched by prefix.

/** Stems are a dictionary's words, sorted by their lower case, for prefix search. */
export interface Stems {
  words: string[]
  lower: string[]
}

/** stemsOf reads the stems of a .dic text: the first line is the count, then "word/FLAGS  morphology". */
export function stemsOf(dic: string): Stems {
  const seen = new Set<string>()
  const lines = dic.split('\n')
  for (let i = 1; i < lines.length; i++) {
    let w = lines[i]
    const cut = w.search(/[/\t ]/)
    if (cut >= 0) w = w.slice(0, cut)
    w = w.trim().replace(/\\\//g, '/')
    if (w.length < 2 || /[\p{N}_.]/u.test(w)) continue
    seen.add(w)
  }
  const words = [...seen].sort((a, b) => {
    const x = a.toLowerCase()
    const y = b.toLowerCase()
    return x < y ? -1 : x > y ? 1 : a < b ? -1 : a > b ? 1 : 0
  })
  return { words, lower: words.map((w) => w.toLowerCase()) }
}

/**
 * completeFrom returns up to limit words longer than prefix that start with
 * it, case ignored: the shortest first, then alphabetically.
 */
export function completeFrom(s: Stems, prefix: string, limit: number): string[] {
  const p = prefix.toLowerCase()
  if (!p) return []
  let lo = 0
  let hi = s.lower.length
  while (lo < hi) {
    const mid = (lo + hi) >> 1
    if (s.lower[mid] < p) lo = mid + 1
    else hi = mid
  }
  const found: string[] = []
  for (let i = lo; i < s.lower.length && s.lower[i].startsWith(p) && found.length < 500; i++) {
    if (s.lower[i].length > p.length) found.push(s.words[i])
  }
  found.sort((a, b) => a.length - b.length || a.localeCompare(b))
  return found.slice(0, limit)
}
