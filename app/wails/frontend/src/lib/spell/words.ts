// The words of a Life Markdown text that the spell checker reads
// (decision 0094). Code, links, frontmatter, math, tags and names that
// look like code are left out, so they are never underlined.

export interface Word {
  from: number
  to: number
  word: string
}

/** A range [from, to) of the text that is not checked. */
export type Range = [number, number]

// What is skipped, each as a pattern over the whole text.
const skips: RegExp[] = [
  /^---\r?\n[\s\S]*?\r?\n---[ \t]*(?:\r?\n|$)/y, // frontmatter, at the start only (sticky at 0)
  /^( {0,3})(`{3,}|~{3,})[^\n]*\n[\s\S]*?(?:\n {0,3}\2[`~]*[ \t]*(?=\n|$)|$(?![\s\S]))/gm, // fenced code
  /(`+)[^`\n][\s\S]*?\1/g, // inline code
  /\$\$[\s\S]*?\$\$/g, // display math
  /(?<![\\$\w])\$(?=\S)[^$\n]*?\S\$(?![\w$])/g, // inline math
  /\[\[[^\]\n]*\]\]/g, // wikilinks
  /\{\{[\s\S]*?\}\}/g, // shortcodes
  /\]\([^)\n]*\)/g, // a link's target
  /^\[[^\]\n]+\]:[ \t]*\S+.*$/gm, // a reference link's definition
  /<\/?[A-Za-z][^>\n]*>/g, // HTML tags and autolinks
  /\b(?:https?|ftp|file|mailto):[^\s<>()]+/gi, // URLs
  /\bwww\.[^\s<>()]+/gi,
  /[\w.+-]+@[\w-]+(?:\.[\w-]+)+/g, // e-mail addresses
  /(?<![\w&])#[\p{L}\p{N}_/-]+/gu, // #tags
  /^ {0,3}\|?(?: *:?-+:? *\|)+ *:?-*:? *$/gm, // a table's separator line
]

/** skipRanges are the parts of text that are not checked, sorted. */
export function skipRanges(text: string): Range[] {
  const out: Range[] = []
  for (const re of skips) {
    re.lastIndex = 0
    if (re.sticky) {
      const m = re.exec(text)
      if (m) out.push([0, m[0].length])
      continue
    }
    for (let m = re.exec(text); m; m = re.exec(text)) {
      if (m[0].length === 0) {
        re.lastIndex++
        continue
      }
      out.push([m.index, m.index + m[0].length])
    }
  }
  out.sort((a, b) => a[0] - b[0])
  return out
}

// A token: letters, marks, digits, _ and apostrophes. Words with digits or _
// are left out after; apostrophes inside a word stay (don't, l'été).
const token = /[\p{L}\p{M}\p{N}_]+(?:['’][\p{L}\p{M}\p{N}_]+)*/gu

/**
 * checkable says whether a token is a word to check: two letters at least,
 * no digit or _, not an acronym (NASA), not camelCase or a code name.
 */
export function checkable(w: string): boolean {
  if (w.length < 2 || /[\p{N}_]/u.test(w)) return false
  const letters = w.replace(/['’]/g, '')
  if (letters.length > 1 && letters === letters.toUpperCase() && letters !== letters.toLowerCase()) return false
  if (/\p{Ll}\p{Lu}/u.test(w)) return false // camelCase, iPhone
  return true
}

/**
 * wordsIn returns the words of text between from and to (whole words that
 * start there), outside skip, which skipRanges(text) gives.
 */
export function wordsIn(text: string, skip: Range[], from = 0, to = text.length): Word[] {
  const out: Word[] = []
  // Start at a word's start.
  while (from > 0 && /[\p{L}\p{M}\p{N}_'’]/u.test(text[from - 1])) from--
  token.lastIndex = from
  let s = 0
  for (let m = token.exec(text); m && m.index < to; m = token.exec(text)) {
    const a = m.index
    const b = a + m[0].length
    while (s < skip.length && skip[s][1] <= a) s++
    let skipped = false
    for (let i = s; i < skip.length && skip[i][0] < b; i++) {
      if (skip[i][1] > a) {
        skipped = true
        break
      }
    }
    // A word stuck to a dot and a letter is a file or host name (main.go).
    if (skipped || /^\.\p{L}/u.test(text.slice(b, b + 2)) || (a > 0 && /\p{L}\./u.test(text.slice(a - 2, a)))) continue
    if (checkable(m[0])) out.push({ from: a, to: b, word: m[0] })
  }
  return out
}
